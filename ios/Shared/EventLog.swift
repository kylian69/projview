import Foundation

/// Une ligne du journal : qui (application, réveil en arrière-plan, widget),
/// quand, et quoi. Sert à mesurer la fréquence réelle accordée par iOS.
struct LogEntry: Codable, Equatable {
    enum Source: String, Codable {
        case app, background, widget, link
    }
    var date: Date
    var source: Source
    var message: String
}

/// Journal horodaté dans le dossier de l'App Group, au format JSON Lines.
/// L'application et l'extension y écrivent toutes deux : chaque accès passe
/// par `NSFileCoordinator`, qui sérialise les écritures entre processus.
struct EventLog {
    var url: URL = AppGroup.containerURL.appendingPathComponent("journal.jsonl")
    /// Au-delà, on ne garde que les `keep` dernières lignes (quelques jours
    /// d'observation tiennent largement).
    var maxLines = 5000
    var keep = 4000

    private static let encoder: JSONEncoder = {
        let e = JSONEncoder()
        e.dateEncodingStrategy = .iso8601
        e.outputFormatting = [.sortedKeys]
        return e
    }()
    private static let decoder: JSONDecoder = {
        let d = JSONDecoder()
        d.dateDecodingStrategy = .iso8601
        return d
    }()

    /// Ajoute une ligne. N'échoue jamais : un journal perdu vaut mieux
    /// qu'une application ou un widget qui plante.
    func append(_ source: LogEntry.Source, _ message: String, at date: Date = .now) {
        guard var line = try? Self.encoder.encode(
            LogEntry(date: date, source: source, message: message)) else { return }
        line.append(0x0A)
        coordinate(writing: true) { url in
            if let h = try? FileHandle(forWritingTo: url) {
                defer { try? h.close() }
                _ = try? h.seekToEnd()
                try? h.write(contentsOf: line)
            } else {
                try? line.write(to: url, options: .atomic)
            }
            trimIfNeeded(url)
        }
    }

    /// Toutes les lignes lisibles, de la plus ancienne à la plus récente.
    /// Une ligne abîmée (écriture interrompue) est ignorée.
    func entries() -> [LogEntry] {
        var out: [LogEntry] = []
        coordinate(writing: false) { url in
            guard let data = try? Data(contentsOf: url) else { return }
            out = data.split(separator: 0x0A).compactMap {
                try? Self.decoder.decode(LogEntry.self, from: Data($0))
            }
        }
        return out
    }

    /// Texte exportable (une ligne par entrée, heure locale ISO 8601).
    func exportText() -> String {
        let f = ISO8601DateFormatter()
        f.timeZone = .current
        return entries()
            .map { "\(f.string(from: $0.date))\t\($0.source.rawValue)\t\($0.message)" }
            .joined(separator: "\n")
    }

    func clear() {
        coordinate(writing: true) { try? FileManager.default.removeItem(at: $0) }
    }

    private func trimIfNeeded(_ url: URL) {
        guard let data = try? Data(contentsOf: url) else { return }
        let lines = data.split(separator: 0x0A)
        guard lines.count > maxLines else { return }
        var kept = Data(lines.suffix(keep).joined(separator: [0x0A]))
        kept.append(0x0A)
        try? kept.write(to: url, options: .atomic)
    }

    private func coordinate(writing: Bool, _ body: (URL) -> Void) {
        var error: NSError?
        let c = NSFileCoordinator()
        if writing {
            c.coordinate(writingItemAt: url, options: [], error: &error, byAccessor: body)
        } else {
            c.coordinate(readingItemAt: url, options: [], error: &error, byAccessor: body)
        }
    }
}
