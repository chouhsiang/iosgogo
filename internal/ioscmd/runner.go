package ioscmd

import (
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/danielpaulus/go-ios/ios"
	"github.com/danielpaulus/go-ios/ios/instruments"
	"github.com/danielpaulus/go-ios/ios/simlocation"
)

// Runner 以 go-ios 函式庫在程序內模擬定位。
type Runner struct {
	mu          sync.Mutex
	locCancel   chan struct{}
	locDone     chan struct{}
	routeCancel chan struct{}
	routeDone   chan struct{}
}

func NewRunner(_ string) *Runner {
	return &Runner{}
}

func (r *Runner) StopLocation() {
	r.mu.Lock()
	cancel := r.locCancel
	done := r.locDone
	r.locCancel = nil
	r.locDone = nil
	r.mu.Unlock()

	if cancel != nil {
		close(cancel)
		<-done
	}
}

func (r *Runner) StopRoute() {
	r.mu.Lock()
	cancel := r.routeCancel
	done := r.routeDone
	r.routeCancel = nil
	r.routeDone = nil
	r.mu.Unlock()

	if cancel != nil {
		close(cancel)
		<-done
	}
}

// StartLocation 使用 instruments LocationSimulation 維持模擬定位（iOS 17+ RSD）。
func (r *Runner) StartLocation(device ios.DeviceEntry, lat, lng float64) error {
	r.StopRoute()
	r.StopLocation()

	cancel := make(chan struct{})
	done := make(chan struct{})

	r.mu.Lock()
	r.locCancel = cancel
	r.locDone = done
	r.mu.Unlock()

	go func() {
		defer close(done)
		if device.SupportsRsd() {
			svc, err := instruments.NewLocationSimulationService(device)
			if err != nil {
				log.Printf("[location] 建立 simulation service 失敗: %v", err)
				return
			}
			defer svc.Close()
			if err := svc.StartSimulateLocation(lat, lng); err != nil {
				log.Printf("[location] 啟動模擬定位失敗: %v", err)
				return
			}
			log.Printf("[location] 模擬定位中 lat=%f lng=%f", lat, lng)
			<-cancel
			if err := svc.StopSimulateLocation(); err != nil {
				log.Printf("[location] 停止模擬定位失敗: %v", err)
			}
			return
		}

		latStr := fmt.Sprintf("%f", lat)
		lonStr := fmt.Sprintf("%f", lng)
		if err := simlocation.SetLocation(device, latStr, lonStr); err != nil {
			log.Printf("[location] setlocation 失敗: %v", err)
			return
		}
		log.Printf("[location] 已設定座標 lat=%s lng=%s", latStr, lonStr)
		<-cancel
	}()

	return nil
}

// StartRoute 播放 GPX 軌跡。
func (r *Runner) StartRoute(device ios.DeviceEntry, gpxPath string) error {
	r.StopLocation()
	r.StopRoute()

	cancel := make(chan struct{})
	done := make(chan struct{})

	r.mu.Lock()
	r.routeCancel = cancel
	r.routeDone = done
	r.mu.Unlock()

	go func() {
		defer close(done)
		defer func() { _ = os.Remove(gpxPath) }()

		var err error
		if device.SupportsRsd() {
			err = playGPXRSD(device, gpxPath, cancel)
		} else {
			err = playGPXLegacy(device, gpxPath, cancel)
		}

		if err != nil {
			log.Printf("[route] GPX 播放失敗: %v", err)
		}
	}()

	return nil
}

func (r *Runner) Shutdown() {
	r.StopLocation()
	r.StopRoute()
}

type gpxFile struct {
	XMLName xml.Name  `xml:"gpx"`
	Tracks  []gpxTrack `xml:"trk"`
}

type gpxTrack struct {
	TrackSegments []gpxTrackSegment `xml:"trkseg"`
}

type gpxTrackSegment struct {
	TrackPoints []gpxTrackPoint `xml:"trkpt"`
}

type gpxTrackPoint struct {
	Lat  string `xml:"lat,attr"`
	Lon  string `xml:"lon,attr"`
	Time string `xml:"time"`
}

func parseGPX(path string) (gpxFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return gpxFile{}, err
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return gpxFile{}, err
	}

	var gpx gpxFile
	if err := xml.Unmarshal(data, &gpx); err != nil {
		return gpxFile{}, err
	}
	return gpx, nil
}

func playGPXRSD(device ios.DeviceEntry, gpxPath string, cancel <-chan struct{}) error {
	gpx, err := parseGPX(gpxPath)
	if err != nil {
		return err
	}

	svc, err := instruments.NewLocationSimulationService(device)
	if err != nil {
		return fmt.Errorf("建立 simulation service: %w", err)
	}
	defer svc.Close()

	log.Printf("[route] 開始播放 GPX（instruments）")
	return playGPXPoints(gpx, cancel, func(lat, lon float64) error {
		return svc.StartSimulateLocation(lat, lon)
	}, func() error {
		return svc.StopSimulateLocation()
	})
}

func playGPXLegacy(device ios.DeviceEntry, gpxPath string, cancel <-chan struct{}) error {
	gpx, err := parseGPX(gpxPath)
	if err != nil {
		return err
	}

	log.Printf("[route] 開始播放 GPX（simlocation）")
	return playGPXPoints(gpx, cancel, func(lat, lon float64) error {
		return simlocation.SetLocation(device, fmt.Sprintf("%f", lat), fmt.Sprintf("%f", lon))
	}, nil)
}

func playGPXPoints(
	gpx gpxFile,
	cancel <-chan struct{},
	setLocation func(lat, lon float64) error,
	onCancel func() error,
) error {
	var lastPointTime time.Time

	for _, track := range gpx.Tracks {
		for _, segment := range track.TrackSegments {
			for _, point := range segment.TrackPoints {
				select {
				case <-cancel:
					if onCancel != nil {
						if err := onCancel(); err != nil {
							log.Printf("[route] 停止模擬定位失敗: %v", err)
						}
					}
					log.Printf("[route] GPX 播放已停止")
					return nil
				default:
				}

				lat, err := strconv.ParseFloat(point.Lat, 64)
				if err != nil {
					return fmt.Errorf("解析緯度 %q: %w", point.Lat, err)
				}
				lon, err := strconv.ParseFloat(point.Lon, 64)
				if err != nil {
					return fmt.Errorf("解析經度 %q: %w", point.Lon, err)
				}

				if !lastPointTime.IsZero() && point.Time != "" {
					currentPointTime, err := time.Parse(time.RFC3339, point.Time)
					if err != nil {
						return fmt.Errorf("解析時間 %q: %w", point.Time, err)
					}
					if wait := currentPointTime.Sub(lastPointTime); wait > 0 {
						if !sleepOrCancel(wait, cancel) {
							if onCancel != nil {
								if err := onCancel(); err != nil {
									log.Printf("[route] 停止模擬定位失敗: %v", err)
								}
							}
							log.Printf("[route] GPX 播放已停止")
							return nil
						}
					}
					lastPointTime = currentPointTime
				} else if point.Time != "" {
					lastPointTime, _ = time.Parse(time.RFC3339, point.Time)
				}

				if err := setLocation(lat, lon); err != nil {
					return err
				}
				log.Printf("[route] 更新位置 lat=%f lng=%f", lat, lon)
			}
		}
	}

	log.Printf("[route] GPX 播放完成")
	return nil
}

func sleepOrCancel(d time.Duration, cancel <-chan struct{}) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-cancel:
		return false
	case <-timer.C:
		return true
	}
}
