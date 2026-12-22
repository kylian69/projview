import Foundation
import Network
import Security
import Testing
@testable import ProjviewApp

/// Serveur TLS jetable sur la boucle locale : note ce qu'il reçoit une fois la
/// connexion chiffrée établie. Sa clé est créée pour le test puis effacée.
private final class TLSServer: @unchecked Sendable {
    private let listener: NWListener
    private let queue = DispatchQueue(label: "tls-server")
    private let tag = Data(UUID().uuidString.utf8)
    private let certificate: SecCertificate
    private var bytes = Data()
    let pin: String

    init() throws {
        let key = try #require(SecKeyCreateRandomKey([
            kSecAttrKeyType: kSecAttrKeyTypeECSECPrimeRandom, kSecAttrKeySizeInBits: 256,
            kSecPrivateKeyAttrs: [kSecAttrIsPermanent: true, kSecAttrApplicationTag: tag],
        ] as CFDictionary, nil))
        let point = try #require(SecKeyCopyPublicKey(key).flatMap { SecKeyCopyExternalRepresentation($0, nil) }) as Data
        pin = try #require(LocalPinning.spkiHash(x963: point))
        // Certificat d'essai dont on remplace la clé publique. Sa signature
        // devient fausse, sans effet ici : seule la clé est vérifiée.
        var der = try #require(Data(base64Encoded: LocalPinningTests.testCert))
        let prefix = Data([0x03, 0x42, 0x00, 0x04])
        let start = try #require(der.range(of: prefix)).upperBound - 1
        der.replaceSubrange(start..<start + 65, with: point)
        certificate = try #require(SecCertificateCreateWithData(nil, der as CFData))
        #expect(SecItemAdd([kSecClass: kSecClassCertificate, kSecValueRef: certificate] as CFDictionary, nil)
                == errSecSuccess)
        var found: CFTypeRef?
        #expect(SecItemCopyMatching([kSecClass: kSecClassIdentity, kSecAttrApplicationTag: tag,
                                     kSecReturnRef: true] as CFDictionary, &found) == errSecSuccess)
        let identity = try #require(sec_identity_create(found as! SecIdentity))
        let tls = NWProtocolTLS.Options()
        sec_protocol_options_set_local_identity(tls.securityProtocolOptions, identity)
        sec_protocol_options_set_min_tls_protocol_version(tls.securityProtocolOptions, .TLSv13)
        let parameters = NWParameters(tls: tls)
        parameters.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: .any)
        listener = try NWListener(using: parameters)
    }

    var received: String { queue.sync { String(decoding: bytes, as: UTF8.self) } }

    func start() async throws -> Int {
        listener.newConnectionHandler = { [self] connection in
            connection.start(queue: queue)
            connection.receive(minimumIncompleteLength: 1, maximumLength: 65_536) { [self] data, _, _, _ in
                guard let data else { return }
                bytes.append(data)
                let reply = Data("HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\n{}".utf8)
                connection.send(content: reply, completion: .contentProcessed { _ in connection.cancel() })
            }
        }
        let (states, out) = AsyncStream.makeStream(of: NWListener.State.self)
        listener.stateUpdateHandler = { out.yield($0) }
        listener.start(queue: queue)
        for await state in states {
            if case .ready = state { break }
            if case .failed(let error) = state { throw error }
        }
        return Int(try #require(listener.port).rawValue)
    }

    func stop() {
        listener.cancel()
        SecItemDelete([kSecClass: kSecClassKey, kSecAttrApplicationTag: tag] as CFDictionary)
        SecItemDelete([kSecClass: kSecClassCertificate, kSecValueRef: certificate] as CFDictionary)
    }
}

@Suite(.serialized)
struct PinnedTLSTests {
    @Test(arguments: [true, false])
    func tokenOnlyReachesPinnedKey(goodPin: Bool) async throws {
        let server = try TLSServer()
        defer { server.stop() }
        let port = try await server.start()
        var request = URLRequest(url: try #require(URL(string: "https://127.0.0.1:\(port)/")), timeoutInterval: 5)
        request.setValue("Bearer jeton-de-test", forHTTPHeaderField: "Authorization")
        let delegate = SummarySessionDelegate(endpoint: ("127.0.0.1", port),
                                              pin: goodPin ? server.pin : Connection.localPin)
        if goodPin {
            #expect(try await SummaryClient.live(request, delegate: delegate).1 == 200)
            #expect(server.received.contains("Bearer jeton-de-test"))
        } else {
            await #expect(throws: FetchError.untrustedLocal) {
                try await SummaryClient.live(request, delegate: delegate)
            }
            #expect(server.received.isEmpty)
        }
    }

    /// Vrai serveur, sans jeton (réponse 401) : `TEST_RUNNER_PROJVIEW_LIVE=1`.
    @Test(.enabled(if: ProcessInfo.processInfo.environment["PROJVIEW_LIVE"] == "1"), arguments: [true, false])
    func realServer(goodPin: Bool) async throws {
        let request = URLRequest(url: try #require(URL(string: Connection.server)), timeoutInterval: 5)
        let delegate = SummarySessionDelegate(pin: goodPin ? Connection.localPin : LocalPinningTests.testCertPin)
        if goodPin {
            #expect(try await SummaryClient.live(request, delegate: delegate).1 == 401)
        } else {
            await #expect(throws: FetchError.untrustedLocal) {
                try await SummaryClient.live(request, delegate: delegate)
            }
        }
    }
}
