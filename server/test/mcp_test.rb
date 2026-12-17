require "test_helper"

# A chat app may name itself with the address of its client ID metadata
# document instead of registering. The site reads that document and holds the
# app to it: the document must name its own address, list the return address,
# and let the app in without a client secret.
class McpTest < ActionDispatch::IntegrationTest
  CLAUDE = "https://claude.ai/oauth/mcp-oauth-client-metadata"
  BACK = "https://claude.ai/api/mcp/auth_callback"

  setup do
    host! "localhost"
    ENV["DEV_LOGIN"] = "U#{SecureRandom.hex(5).upcase}"
    Mcp::PUBLISHED.clear
    # The documents on the internet, by address, as this test serves them.
    @docs = {}
    docs = @docs
    @fetch = Mcp.method(:fetch_document)
    Mcp.define_singleton_method(:fetch_document) { |url| docs[url] && [JSON.generate(docs[url]), 300] }
  end

  teardown do
    fetch = @fetch
    Mcp.define_singleton_method(:fetch_document) { |url| fetch.call(url) }
    ENV.delete("DEV_LOGIN")
  end

  def doc(id, more = {}) = { client_id: id, client_name: "Claude", redirect_uris: [BACK], token_endpoint_auth_method: "none" }.merge(more)

  def ask(id) = { client_id: id, redirect_uri: BACK, state: "st", code_challenge: Helios.b64url(Helios.sha256("v" * 50)), code_challenge_method: "S256", response_type: "code" }

  test "Claude connects with its published identity, and the key is named for it" do
    @docs[CLAUDE] = doc(CLAUDE)
    get "/.well-known/oauth-authorization-server"
    assert_equal true, JSON.parse(response.body)["client_id_metadata_document_supported"]

    get "/oauth/authorize", params: ask(CLAUDE)
    assert_response 200
    assert_match(/Claude/, response.body)
    post "/oauth/authorize", params: ask(CLAUDE).merge(decision: "allow"), headers: { "Origin" => "http://localhost" }
    to = URI(response.location)
    assert_equal BACK, "#{to.scheme}://#{to.host}#{to.path}"
    code = URI.decode_www_form(to.query).to_h["code"]

    post "/oauth/token", params: { grant_type: "authorization_code", code: code, redirect_uri: BACK, client_id: CLAUDE, code_verifier: "v" * 50 }
    assert_response 200
    key = JSON.parse(response.body)["access_token"]
    assert_equal "Claude connector", DB.first("SELECT name FROM sync_keys WHERE hash = ?", Auth.key_hash(key))[:name]
  end

  test "a document that names another address, or lists another return address, isn't trusted" do
    evil = "https://evil.example/claude.json"
    @docs[evil] = doc(CLAUDE, redirect_uris: ["https://evil.example/cb"])
    get "/oauth/authorize", params: ask(evil)
    assert_response 400
    assert_match(/evil\.example/, response.body)

    @docs[CLAUDE] = doc(CLAUDE, redirect_uris: ["https://claude.ai/other"])
    get "/oauth/authorize", params: ask(CLAUDE)
    assert_response 400
  end

  test "an app must be able to sign in without a client secret" do
    chatgpt = "https://chatgpt.com/oauth/client.json"
    @docs[chatgpt] = doc(chatgpt, client_name: "ChatGPT", token_endpoint_auth_method: "private_key_jwt")
    assert_nil Mcp.read_client(chatgpt)
    # ChatGPT's own document prefers a signed key but also allows none.
    Mcp::PUBLISHED.clear
    @docs[chatgpt][:token_endpoint_auth_methods_supported] = %w[none private_key_jwt]
    assert_equal "chatgpt", Mcp.read_client(chatgpt)[:tool]
  end

  test "the site never asks an address inside its own network for a document" do
    ["::ffff:10.0.0.1", "169.254.169.254", "127.0.0.2", "100.64.1.1", "fd00::1", "0.0.0.0"].each { |ip| assert Mcp.internal?(IPAddr.new(ip)), ip }
    ["8.8.8.8", "2606:4700::1"].each { |ip| refute Mcp.internal?(IPAddr.new(ip)), ip }
    ["https://127.0.0.1/x", "https://claude.ai:8443/x", "https://claude.ai/x?y=1", "http://claude.ai/x"].each { |id| refute Mcp.published?(id), id }
  end
end
