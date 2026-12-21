import AppIntents
import WidgetKit

struct WidgetSelection: WidgetConfigurationIntent {
    static let title: LocalizedStringResource = "Sessions projview"
    @Parameter(title: "Suivre") var target: FollowTarget?
    var scope: WidgetScope { target?.scope ?? .all }
}

struct FollowTarget: AppEntity {
    static let typeDisplayRepresentation = TypeDisplayRepresentation(name: "Suivi")
    static let defaultQuery = TargetQuery()
    let scope: WidgetScope
    let label: String
    var id: String { scope.id }
    var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(label)") }
}

struct TargetQuery: EntityQuery {
    func entities(for identifiers: [String]) async throws -> [FollowTarget] {
        let options = try await suggestedEntities()
        return identifiers.compactMap { id in
            guard let scope = WidgetScope(id: id) else { return nil }
            return options.first { $0.id == id } ?? FollowTarget(scope: scope, label: scope.empty)
        }
    }

    func suggestedEntities() async throws -> [FollowTarget] {
        let rows = SummaryStore().load()?.sessions ?? []
        var choices = [FollowTarget(scope: .all, label: "Toutes les sessions"),
                       FollowTarget(scope: .pinned, label: "Sessions épinglées")]
        for project in Set(rows.map(\.project)).sorted() {
            choices.append(FollowTarget(scope: .project(project), label: "Projet · \(project)"))
        }
        for row in rows {
            let name = "\(row.project) · \(row.agent.label) · \(row.id.suffix(8))"
            choices.append(FollowTarget(scope: .session(row.id), label: name))
        }
        return choices
    }
}
