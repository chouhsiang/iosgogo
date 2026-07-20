import Cocoa

private let apiURL = URL(string: "http://127.0.0.1:8964/api/health")!

final class AppDelegate: NSObject, NSApplicationDelegate {
    private var window: NSWindow!
    private var statusLabel: NSTextField!
    private var startButton: NSButton!
    private var stopButton: NSButton!
    private var developerModeButton: NSButton!
    private var apiProcess: Process?
    private var isChangingState = false

    private var resourcesURL: URL {
        Bundle.main.resourceURL!
    }

    private var iosURL: URL {
        resourcesURL.appendingPathComponent("bin/ios")
    }

    private var apiBinURL: URL {
        resourcesURL.appendingPathComponent("bin/iosgogo")
    }

    private var supportURL: URL {
        FileManager.default.homeDirectoryForCurrentUser
            .appendingPathComponent("Library/Application Support/iosgogo", isDirectory: true)
    }

    private var logsURL: URL {
        FileManager.default.homeDirectoryForCurrentUser
            .appendingPathComponent("Library/Logs/iosgogo", isDirectory: true)
    }

    private var apiPIDURL: URL { supportURL.appendingPathComponent("api.pid") }

    func applicationDidFinishLaunching(_ notification: Notification) {
        if let icon = loadAppIcon() {
            NSApp.applicationIconImage = icon
        }
        buildWindow()
        NSApp.activate(ignoringOtherApps: true)
        refreshStatus()
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        true
    }

    private func buildWindow() {
        window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 420, height: 380),
            styleMask: [.titled, .closable, .miniaturizable],
            backing: .buffered,
            defer: false
        )
        window.title = "iosgogo"
        window.center()
        window.isReleasedWhenClosed = false

        let iconView = NSImageView()
        iconView.imageScaling = .scaleProportionallyUpOrDown
        iconView.image = loadAppIcon()
        iconView.translatesAutoresizingMaskIntoConstraints = false

        let title = NSTextField(labelWithString: "iosgogo")
        title.font = .systemFont(ofSize: 22, weight: .semibold)
        title.alignment = .center

        let versionLabel = NSTextField(labelWithString: "v\(appVersion)")
        versionLabel.font = .systemFont(ofSize: 12, weight: .medium)
        versionLabel.textColor = .secondaryLabelColor
        versionLabel.alignment = .center

        statusLabel = NSTextField(labelWithString: "正在檢查服務狀態…")
        statusLabel.font = .systemFont(ofSize: 13)
        statusLabel.textColor = .secondaryLabelColor
        statusLabel.alignment = .center

        startButton = NSButton(title: "啟動", target: self, action: #selector(startService))
        startButton.bezelStyle = .rounded
        startButton.keyEquivalent = "\r"

        stopButton = NSButton(title: "停用", target: self, action: #selector(stopService))
        stopButton.bezelStyle = .rounded

        developerModeButton = NSButton(
            title: "開啟手機開發者模式",
            target: self,
            action: #selector(enableDeveloperMode)
        )
        developerModeButton.bezelStyle = .rounded

        let developerModeHint = NSTextField(
            wrappingLabelWithString: "首次使用前，請先開啟 iPhone 的開發者模式，才能正常模擬定位。"
        )
        developerModeHint.font = .systemFont(ofSize: 12)
        developerModeHint.textColor = .secondaryLabelColor
        developerModeHint.alignment = .center
        developerModeHint.maximumNumberOfLines = 2

        let buttons = NSStackView(views: [startButton, stopButton])
        buttons.orientation = .horizontal
        buttons.spacing = 12
        buttons.distribution = .fillEqually

        let developerModeStack = NSStackView(views: [developerModeButton, developerModeHint])
        developerModeStack.orientation = .vertical
        developerModeStack.spacing = 6
        developerModeStack.alignment = .centerX

        let header = NSStackView(views: [iconView, title, versionLabel])
        header.orientation = .vertical
        header.spacing = 8
        header.alignment = .centerX

        let stack = NSStackView(views: [header, statusLabel, buttons, developerModeStack])
        stack.orientation = .vertical
        stack.spacing = 18
        stack.alignment = .centerX
        stack.translatesAutoresizingMaskIntoConstraints = false

        guard let content = window.contentView else { return }
        content.addSubview(stack)
        NSLayoutConstraint.activate([
            stack.leadingAnchor.constraint(equalTo: content.leadingAnchor, constant: 44),
            stack.trailingAnchor.constraint(equalTo: content.trailingAnchor, constant: -44),
            stack.centerYAnchor.constraint(equalTo: content.centerYAnchor),
            iconView.widthAnchor.constraint(equalToConstant: 72),
            iconView.heightAnchor.constraint(equalToConstant: 72),
            buttons.widthAnchor.constraint(equalToConstant: 250),
            startButton.widthAnchor.constraint(equalToConstant: 119),
            stopButton.widthAnchor.constraint(equalToConstant: 119),
            developerModeButton.widthAnchor.constraint(equalToConstant: 250),
            developerModeHint.widthAnchor.constraint(equalToConstant: 280),
        ])
        window.makeKeyAndOrderFront(nil)
    }

    @objc private func startService() {
        guard !isChangingState else { return }
        setBusy(true, message: "正在啟動服務…")

        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            guard let self else { return }
            do {
                try self.validateBundle()
                try self.createRuntimeDirectories()

                if !self.isURLAvailable(apiURL, timeout: 1) {
                    try self.launchAPI()
                    guard self.waitForURL(apiURL, attempts: 60, interval: 0.5) else {
                        let logHint = self.logsURL.appendingPathComponent("api.log").path
                        throw AppError.message("本機 API 啟動逾時，請查看記錄檔：\(logHint)")
                    }
                }

                DispatchQueue.main.async {
                    self.setBusy(false, message: "服務運行中 · http://127.0.0.1:8964")
                    self.applyRunningState(true)
                    self.openFrontend()
                }
            } catch {
                DispatchQueue.main.async {
                    self.setBusy(false, message: "服務尚未啟動")
                    self.applyRunningState(false)
                    self.showError(error.localizedDescription)
                }
            }
        }
    }

    @objc private func stopService() {
        guard !isChangingState else { return }
        setBusy(true, message: "正在停用服務…")

        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            guard let self else { return }
            self.stopAPI()
            DispatchQueue.main.async {
                self.setBusy(false, message: "服務已停用")
                self.applyRunningState(false)
            }
        }
    }

    @objc private func enableDeveloperMode() {
        guard !isChangingState else { return }

        let confirmation = NSAlert()
        confirmation.alertStyle = .informational
        confirmation.messageText = "開啟 iPhone 開發者模式"
        confirmation.informativeText = """
        初次使用請先用 USB 線將 iPhone 接到這台 Mac，解鎖手機，並在手機上選擇「信任」此電腦。

        執行過程中 iPhone 可能會重新啟動。重新啟動後，請依手機畫面完成確認。
        """
        confirmation.addButton(withTitle: "繼續")
        confirmation.addButton(withTitle: "取消")
        guard confirmation.runModal() == .alertFirstButtonReturn else { return }

        setBusy(true, message: "正在開啟 iPhone 開發者模式…")
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            guard let self else { return }
            do {
                try self.validateBundle()
                try self.runDeveloperModeCommand()
                let serviceRunning = self.isURLAvailable(apiURL, timeout: 1)
                DispatchQueue.main.async {
                    self.setBusy(
                        false,
                        message: serviceRunning
                            ? "服務運行中 · http://127.0.0.1:8964"
                            : "服務尚未啟動"
                    )
                    self.applyRunningState(serviceRunning)
                    self.showInformation(
                        title: "已送出開發者模式指令",
                        message: "請留意 iPhone 畫面。若手機重新啟動，請解鎖後依提示確認開啟開發者模式。"
                    )
                }
            } catch {
                let serviceRunning = self.isURLAvailable(apiURL, timeout: 1)
                DispatchQueue.main.async {
                    self.setBusy(
                        false,
                        message: serviceRunning
                            ? "服務運行中 · http://127.0.0.1:8964"
                            : "服務尚未啟動"
                    )
                    self.applyRunningState(serviceRunning)
                    self.showError(
                        error.localizedDescription,
                        title: "無法開啟開發者模式"
                    )
                }
            }
        }
    }

    private func refreshStatus() {
        DispatchQueue.global(qos: .utility).async { [weak self] in
            guard let self else { return }
            let running = self.isURLAvailable(apiURL, timeout: 1)
            DispatchQueue.main.async {
                self.statusLabel.stringValue = running
                    ? "服務運行中 · http://127.0.0.1:8964"
                    : "服務尚未啟動"
                self.applyRunningState(running)
            }
        }
    }

    private var appVersion: String {
        Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "1.0.0"
    }

    private func loadAppIcon() -> NSImage? {
        let png = resourcesURL.appendingPathComponent("AppIcon.png")
        if FileManager.default.fileExists(atPath: png.path),
           let image = NSImage(contentsOf: png) {
            return image
        }
        let icns = resourcesURL.appendingPathComponent("AppIcon.icns")
        if FileManager.default.fileExists(atPath: icns.path),
           let image = NSImage(contentsOf: icns) {
            return image
        }
        return NSImage(named: NSImage.applicationIconName)
    }

    private func validateBundle() throws {
        guard FileManager.default.isExecutableFile(atPath: iosURL.path) else {
            throw AppError.message("APP 內找不到 go-ios CLI")
        }
        guard FileManager.default.isExecutableFile(atPath: apiBinURL.path) else {
            throw AppError.message("APP 內找不到 API 程式")
        }
    }

    private func createRuntimeDirectories() throws {
        try FileManager.default.createDirectory(at: supportURL, withIntermediateDirectories: true)
        try FileManager.default.createDirectory(at: logsURL, withIntermediateDirectories: true)
    }

    private func launchAPI() throws {
        let logURL = logsURL.appendingPathComponent("api.log")
        if !FileManager.default.fileExists(atPath: logURL.path) {
            FileManager.default.createFile(atPath: logURL.path, contents: nil)
        }
        let logHandle = try FileHandle(forWritingTo: logURL)
        try logHandle.seekToEnd()

        let process = Process()
        process.executableURL = apiBinURL
        process.arguments = []
        process.standardOutput = logHandle
        process.standardError = logHandle
        var environment = ProcessInfo.processInfo.environment
        environment["IOSGOGO_IOS_BIN"] = iosURL.path
        environment["IOSGOGO_TUNNEL_AGENT"] = "http://127.0.0.1:28100"
        environment["IOSGOGO_LISTEN"] = "127.0.0.1:8964"
        process.environment = environment
        process.terminationHandler = { [weak self] _ in
            try? FileManager.default.removeItem(at: self?.apiPIDURL ?? URL(fileURLWithPath: "/dev/null"))
        }
        try process.run()
        apiProcess = process
        try String(process.processIdentifier).write(to: apiPIDURL, atomically: true, encoding: .utf8)
    }

    private func runDeveloperModeCommand() throws {
        let process = Process()
        let output = Pipe()
        process.executableURL = iosURL
        process.arguments = ["devmode", "enable"]
        process.standardOutput = output
        process.standardError = output

        try process.run()
        let outputData = output.fileHandleForReading.readDataToEndOfFile()
        process.waitUntilExit()
        guard process.terminationStatus == 0 else {
            let details = String(data: outputData, encoding: .utf8)?
                .trimmingCharacters(in: .whitespacesAndNewlines)
            throw AppError.message(
                details?.isEmpty == false
                    ? details!
                    : "請確認 iPhone 已透過 USB 連接、解鎖並信任此電腦。"
            )
        }
    }

    private func stopAPI() {
        if let process = apiProcess, process.isRunning {
            process.terminate()
            for _ in 0..<20 where process.isRunning {
                Thread.sleep(forTimeInterval: 0.1)
            }
            if process.isRunning {
                kill(process.processIdentifier, SIGKILL)
            }
        } else if let pid = readPID(apiPIDURL) {
            kill(pid, SIGTERM)
        }
        apiProcess = nil
        try? FileManager.default.removeItem(at: apiPIDURL)
    }

    private func readPID(_ url: URL) -> pid_t? {
        guard let value = try? String(contentsOf: url, encoding: .utf8),
              let pid = Int32(value.trimmingCharacters(in: .whitespacesAndNewlines)) else {
            return nil
        }
        return pid
    }

    private func isURLAvailable(_ url: URL, timeout: TimeInterval) -> Bool {
        let semaphore = DispatchSemaphore(value: 0)
        var succeeded = false
        var request = URLRequest(url: url)
        request.timeoutInterval = timeout
        let task = URLSession.shared.dataTask(with: request) { _, response, _ in
            if let http = response as? HTTPURLResponse {
                succeeded = (200..<500).contains(http.statusCode)
            }
            semaphore.signal()
        }
        task.resume()
        _ = semaphore.wait(timeout: .now() + timeout + 0.5)
        task.cancel()
        return succeeded
    }

    private func waitForURL(_ url: URL, attempts: Int, interval: TimeInterval) -> Bool {
        for _ in 0..<attempts {
            if isURLAvailable(url, timeout: 0.5) { return true }
            Thread.sleep(forTimeInterval: interval)
        }
        return false
    }

    private func setBusy(_ busy: Bool, message: String) {
        isChangingState = busy
        statusLabel.stringValue = message
        startButton.isEnabled = !busy
        stopButton.isEnabled = !busy
        developerModeButton.isEnabled = !busy
    }

    private func applyRunningState(_ running: Bool) {
        startButton.isEnabled = !running && !isChangingState
        stopButton.isEnabled = running && !isChangingState
        developerModeButton.isEnabled = !isChangingState
    }

    private func openFrontend() {
        guard let url = URL(string: "https://chouhsiang.github.io/pikmin-go/") else { return }
        NSWorkspace.shared.open(url)
    }

    private func showInformation(title: String, message: String) {
        let alert = NSAlert()
        alert.alertStyle = .informational
        alert.messageText = title
        alert.informativeText = message
        alert.addButton(withTitle: "好")
        alert.runModal()
    }

    private func showError(_ message: String, title: String = "無法啟動服務") {
        let alert = NSAlert()
        alert.alertStyle = .warning
        alert.messageText = title
        alert.informativeText = message
        alert.addButton(withTitle: "好")
        alert.runModal()
    }
}

private enum AppError: LocalizedError {
    case message(String)

    var errorDescription: String? {
        switch self {
        case .message(let message): message
        }
    }
}

let application = NSApplication.shared
let delegate = AppDelegate()
application.delegate = delegate
application.setActivationPolicy(.regular)
application.run()
