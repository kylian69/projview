import SwiftUI
import WidgetKit

@main
struct ProjviewWidgetsBundle: WidgetBundle {
    var body: some Widget {
        SummaryWidget()
        NetworkSummaryWidget()
        LiveActivityWidget()
    }
}

/// Widget principal : lit le résumé rangé par l'application dans l'App Group.
/// Tous les formats : écran d'accueil et écran verrouillé.
struct SummaryWidget: Widget {
    static let kind = "summary"

    var body: some WidgetConfiguration {
        AppIntentConfiguration(kind: Self.kind, intent: WidgetSelection.self,
                            provider: SummaryProvider(kind: Self.kind, network: false)) {
            SummaryWidgetView(entry: $0)
        }
        .configurationDisplayName("Sessions projview")
        .description("Sessions actives et celles qui attendent une action.")
        .supportedFamilies([.systemSmall, .systemMedium, .systemLarge,
                            .accessoryCircular, .accessoryRectangular, .accessoryInline])
    }
}

/// Variante d'étude : le widget fait lui-même la requête réseau à chaque
/// actualisation, pour comparer avec la lecture de l'App Group.
struct NetworkSummaryWidget: Widget {
    static let kind = "summary-network"

    var body: some WidgetConfiguration {
        AppIntentConfiguration(kind: Self.kind, intent: WidgetSelection.self,
                            provider: SummaryProvider(kind: Self.kind, network: true)) {
            SummaryWidgetView(entry: $0)
        }
        .configurationDisplayName("projview (réseau)")
        .description("Essai : lit le résumé lui-même sur le réseau.")
        .supportedFamilies([.systemSmall, .systemMedium])
    }
}
