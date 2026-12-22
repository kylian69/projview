import CryptoKit
import Foundation
import Security
import Testing
@testable import ProjviewApp

/// Épinglage du serveur local en HTTPS (D46).
struct LocalPinningTests {
    /// Point X9.63 de la clé publique du serveur (donnée publique), tel que
    /// le rend SecKeyCopyExternalRepresentation.
    static let serverPoint = "BHonxiufPdjGD9QCIvyV1Fiw0OB/0jafnoB6h8PIjzjRa3h1SRa6L0O/a3+0/MLCUoE7Wj8jWnT7JZdjSmQBueY="
    /// Certificat auto-signé jetable (P-256), clé privée détruite ; son
    /// empreinte a été calculée par openssl, comme curl --pinnedpubkey.
    static let testCert = "MIIBhTCCASugAwIBAgIUcvApH8jxBW8d19tWYZsms4Vh9XkwCgYIKoZIzj0EAwIwGDEWMBQGA1UEAwwNcHJvanZpZXctdGVzdDAeFw0yNjEyMjIxMTA1MDZaFw0zNjEyMTkxMTA1MDZaMBgxFjAUBgNVBAMMDXByb2p2aWV3LXRlc3QwWTATBgcqhkjOPQIBBggqhkjOPQMBBwNCAASez0j97/h0CUVApI1yiIa5mWvnKuu5UfK6ENy1nf9B2lMee2ufOurg1aLdi7cPRm55eXWtjoApiw2G1T4Evr5Mo1MwUTAdBgNVHQ4EFgQUiIvAf2eozyGjKbq4STzRxsgpQeAwHwYDVR0jBBgwFoAUiIvAf2eozyGjKbq4STzRxsgpQeAwDwYDVR0TAQH/BAUwAwEB/zAKBggqhkjOPQQDAgNIADBFAiEAqFa4QphEhoXWb32S9SSyMz/op5r87DoHOTDLmcIBn8cCIGlPKtjok0S1UCZwEmBXndTzzKWzhTohgzoN1DILN3rb"
    static let testCertPin = "jMLl0Kn/Gn+uayxWHlpcUqGXRJSKGSOL0vYmlneXMMM="

    static func trust(_ base64: String) throws -> SecTrust {
        let der = try #require(Data(base64Encoded: base64))
        let cert = try #require(SecCertificateCreateWithData(nil, der as CFData))
        var trust: SecTrust?
        #expect(SecTrustCreateWithCertificates(cert, SecPolicyCreateSSL(true, "192.168.1.21" as CFString),
                                               &trust) == errSecSuccess)
        return try #require(trust)
    }

    @Test func serverKeyMatchesPin() throws {
        let point = try #require(Data(base64Encoded: Self.serverPoint))
        #expect(LocalPinning.spkiHash(x963: point) == Connection.localPin)
    }

    @Test func hashIsSPKIDigest() {
        let key = P256.Signing.PrivateKey().publicKey
        let expected = Data(SHA256.hash(data: key.derRepresentation)).base64EncodedString()
        #expect(LocalPinning.spkiHash(x963: key.x963Representation) == expected)
        #expect(LocalPinning.spkiHash(x963: Data([1, 2, 3])) == nil)
    }

    @Test func trustKeyHashMatchesOpenSSL() throws {
        #expect(LocalPinning.spkiHash(of: try Self.trust(Self.testCert)) == Self.testCertPin)
    }

    @Test func decisions() throws {
        let ep = try #require(Connection.pinnedEndpoint)
        #expect(ep.host == "192.168.1.21" && ep.port == 8443)
        #expect(LocalPinning.decide(host: ep.host, port: ep.port, hash: Connection.localPin) == .accept)
        #expect(LocalPinning.decide(host: ep.host, port: ep.port, hash: Self.testCertPin) == .reject)
        #expect(LocalPinning.decide(host: ep.host, port: ep.port, hash: nil) == .reject)
        #expect(LocalPinning.decide(host: "projview.lumero.fr", port: 443, hash: nil) == .systemDefault)
        #expect(LocalPinning.decide(host: ep.host, port: 8090, hash: nil) == .systemDefault)
    }
}

struct LocalHTTPSClientTests {
    struct Env {
        let suite = UUID().uuidString
        let defaults: UserDefaults
        let file: URL
        let store: SummaryStore
        let secrets: SecretStore
        let log = EventLogTests.tempLog()
        init() throws {
            defaults = try #require(UserDefaults(suiteName: suite))
            file = FileManager.default.temporaryDirectory.appendingPathComponent(suite)
            store = SummaryStore(defaults: defaults, fileURL: file)
            secrets = SecretStore(account: suite, accessGroup: nil)
        }
        func clean() {
            [secrets, secrets.accessID, secrets.accessSecret].forEach { $0.delete() }
            log.clear()
            defaults.removePersistentDomain(forName: suite)
            try? FileManager.default.removeItem(at: file)
        }
    }

    @Test(arguments: [true, false])
    func unknownLocalKeyFallsBackToTunnel(withAccess: Bool) async throws {
        let env = try Env()
        defer { env.clean() }
        #expect(env.secrets.save("jeton-de-test") == 0)
        if withAccess {
            #expect(env.secrets.accessID.save("id-de-test") == 0)
            #expect(env.secrets.accessSecret.save("secret-de-test") == 0)
        }
        let data = try SummaryTests.fixture()
        var urls = [String]()
        let client = SummaryClient(store: env.store, secrets: env.secrets, log: env.log) { request in
            urls.append(request.url?.absoluteString ?? "")
            if request.url?.absoluteString == Connection.server { throw FetchError.untrustedLocal }
            return (data, 200)
        }
        if withAccess {
            let receipt = try await client.fetch(from: .widget)
            #expect(receipt.route == "Tunnel")
            #expect(urls == [Connection.server, Connection.tunnel])
        } else {
            await #expect(throws: FetchError.untrustedLocal) { try await client.fetch(from: .widget) }
            #expect(urls == [Connection.server])
        }
        #expect(env.log.exportText().contains("Serveur local non reconnu"))
        #expect(!env.log.exportText().contains("jeton-de-test"))
    }

    @Test func legacyAddressIsMigrated() throws {
        let env = try Env()
        defer { env.clean() }
        env.store.summaryURL = URL(string: Connection.legacyServer)
        #expect(env.secrets.save("jeton-de-test") == 0)
        let saved = Connection.saved(env.store, env.secrets)
        #expect(saved.localURL == Connection.server)
        #expect(env.store.summaryURL?.absoluteString == Connection.server)
        #expect(saved.bearer == "jeton-de-test")
        #expect(throws: Never.self) { try saved.validate() }
    }

    @Test func noPlainHTTP() {
        #expect(Connection.server.hasPrefix("https://"))
        var c = Connection()
        c.bearer = "jeton-de-test"
        c.localURL = Connection.legacyServer
        #expect(throws: FetchError.address) { try c.validate() }
    }
}
