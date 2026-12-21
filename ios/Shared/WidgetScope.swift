import Foundation

enum WidgetScope: Hashable {
    case all, pinned, project(String), session(String)

    var id: String {
        switch self {
        case .all: "all"
        case .pinned: "pinned"
        case .project(let name): "project/" + name
        case .session(let id): "session/" + id
        }
    }

    init?(id: String) {
        if id == "all" { self = .all }
        else if id == "pinned" { self = .pinned }
        else if id.hasPrefix("project/") { self = .project(String(id.dropFirst(8))) }
        else if id.hasPrefix("session/") { self = .session(String(id.dropFirst(8))) }
        else { return nil }
    }

    var empty: String {
        switch self {
        case .all: "Aucune session"
        case .pinned: "Aucune épingle"
        case .project: "Projet absent du résumé"
        case .session: "Session absente du résumé"
        }
    }

    func apply(to source: Summary) -> Summary {
        guard self != .all else { return source }
        let rows = source.sessions.filter { row in
            switch self {
            case .all: true
            case .pinned: row.pinned
            case .project(let name): row.project == name
            case .session(let id): row.id == id
            }
        }
        let active = rows.filter { ![.closed, .silent].contains($0.state) }.count
        return Summary(generatedAt: source.generatedAt, waiting: rows.filter { $0.state == .waiting }.count,
                       active: active, sessions: rows)
    }
}
