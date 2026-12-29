import QuietGuestCore
import UserNotifications

@MainActor
final class Notifier: NSObject, UNUserNotificationCenterDelegate {
    private let open: (String) -> Void

    init(open: @escaping (String) -> Void) {
        self.open = open
        super.init()
        let center = UNUserNotificationCenter.current()
        center.delegate = self
        center.requestAuthorization(options: [.alert, .sound]) { _, _ in }
    }

    func show(_ news: News) {
        let content = UNMutableNotificationContent()
        content.title = news.title
        content.body = news.body
        content.userInfo = ["path": news.path]
        UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: news.id, content: content, trigger: nil))
    }

    nonisolated func userNotificationCenter(_: UNUserNotificationCenter, willPresent _: UNNotification) async -> UNNotificationPresentationOptions {
        [.banner, .list]
    }

    nonisolated func userNotificationCenter(_: UNUserNotificationCenter, didReceive response: UNNotificationResponse) async {
        guard let path = response.notification.request.content.userInfo["path"] as? String else { return }
        await open(path)
    }
}
