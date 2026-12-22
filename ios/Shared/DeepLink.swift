import Foundation

/// Liens `projview://…` ouverts par un widget ou une Live Activity. Les liens
/// universels étant indisponibles avec un compte gratuit, un toucher ouvre
/// l'application native, qui propose ensuite la PWA dans Safari.
enum DeepLink: Equatable {
    case home
    case session(id: String)

    /// `projview://session/<id>` ou `projview://` (accueil). Tout le reste,
    /// y compris un identifiant suspect, est refusé (`nil`).
    init?(url: URL) {
        guard url.scheme?.lowercased() == AppGroup.urlScheme else { return nil }
        let host = url.host?.lowercased() ?? ""
        let parts = url.path.split(separator: "/").map(String.init)
        switch (host, parts.count) {
        case ("", 0), ("home", 0):
            self = .home
        case ("session", 1) where Self.isValidID(parts[0]):
            self = .session(id: parts[0])
        default:
            return nil
        }
    }

    var url: URL {
        switch self {
        case .home: URL(string: "\(AppGroup.urlScheme)://home")!
        case .session(let id): URL(string: "\(AppGroup.urlScheme)://session/\(id)")!
        }
    }

    /// Même lien, marqué comme venant de la Live Activity (pour le journal).
    var activityURL: URL { url.appending(queryItems: [URLQueryItem(name: "de", value: "activite")]) }

    static func isFromActivity(_ url: URL) -> Bool { url.query() == "de=activite" }

    /// Identifiants de session projview : UUID Claude ou `codex-…`.
    static func isValidID(_ id: String) -> Bool {
        guard (1...128).contains(id.count) else { return false }
        return id.unicodeScalars.allSatisfy {
            CharacterSet.alphanumerics.contains($0) && $0.isASCII || $0 == "-" || $0 == "_" || $0 == "."
        } && id != "." && id != ".."
    }

    /// Page de la session dans la PWA (`<origine>/#/session/<id>`).
    static func webURL(base: URL, sessionID: String) -> URL? {
        guard isValidID(sessionID) else { return nil }
        var c = URLComponents(url: base, resolvingAgainstBaseURL: false)
        c?.path = "/"
        c?.query = nil
        c?.fragment = "/session/\(sessionID)"
        return c?.url
    }
}

/// Lien vers la conversation d'origine, dans l'app Claude ou ChatGPT (D49).
/// Mêmes règles que `web/src/lib/external.js`.
struct ExternalLink: Equatable {
    let url: URL
    /// « Claude » ou « ChatGPT ».
    let app: String

    /// `nil` si l'identifiant n'a pas exactement la forme attendue (terminal
    /// sans Remote Control, valeur suspecte) : pas de bouton.
    init?(_ session: SessionSummary) {
        if session.id.hasPrefix("codex-") {
            let thread = session.id.dropFirst("codex-".count)
            guard thread.wholeMatch(of: /[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}/) != nil,
                  let url = URL(string: "https://chatgpt.com/codex/open-app?codex_thread_id=\(thread)")
            else { return nil }
            self.url = url
            app = "ChatGPT"
        } else {
            guard let remote = session.remoteId,
                  remote.wholeMatch(of: /session_[A-Za-z0-9]{10,64}/) != nil,
                  let url = URL(string: "https://claude.ai/code/\(remote)") else { return nil }
            self.url = url
            app = "Claude"
        }
    }
}
