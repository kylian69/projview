import SwiftUI
import WidgetKit

@main
struct ProjviewWidgetsBundle: WidgetBundle {
    var body: some Widget {
        SummaryWidget()
        LiveActivityWidget()
    }
}

/// Tous les formats : écran d'accueil et écran verrouillé.
struct SummaryWidget: Widget {
    static let kind = "summary"

    var body: some WidgetConfiguration {
        AppIntentConfiguration(kind: Self.kind, intent: WidgetSelection.self,
                            provider: SummaryProvider()) {
            SummaryWidgetView(entry: $0)
        }
        .configurationDisplayName("Sessions projview")
        .description("Sessions actives et celles qui attendent une action.")
        .supportedFamilies([.systemSmall, .systemMedium, .systemLarge,
                            .accessoryCircular, .accessoryRectangular, .accessoryInline])
    }
}

