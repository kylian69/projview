import SwiftUI

@main
struct ProjviewApp: App {
    @State private var model = AppModel()
    @Environment(\.scenePhase) private var scenePhase

    var body: some Scene {
        WindowGroup {
            ContentView(model: model)
                .onOpenURL { model.open($0) }
        }
        .onChange(of: scenePhase) { _, phase in
            switch phase {
            case .active:
                model.log.append(.app, "premier plan")
                model.reloadFromStore()
            case .background:
                model.log.append(.app, "arrière-plan")
                BackgroundRefresh.schedule(log: model.log)
            default:
                break
            }
        }
        .backgroundTask(.appRefresh(AppGroup.refreshTaskID)) {
            await BackgroundRefresh.run()
        }
    }
}
