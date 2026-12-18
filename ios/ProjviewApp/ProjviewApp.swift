import SwiftUI

@main
struct ProjviewApp: App {
    @State private var model = AppModel()
    @Environment(\.scenePhase) private var scenePhase

    var body: some Scene {
        WindowGroup {
            ContentView(model: model)
                .onOpenURL { model.open($0) }
                #if DEBUG
                .task { await model.runDemoIfAsked() }
                #endif
        }
        .onChange(of: scenePhase) { _, phase in
            switch phase {
            case .active:
                model.log.append(.app, "premier plan")
                ActivityCensus.log(model.log)
                model.reloadFromStore()
                Task { await model.updateActivities() }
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
