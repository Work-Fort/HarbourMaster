RSpec.shared_examples "a no-cache endpoint" do
  it "sets Cache-Control: no-store" do
    expect(last_response.headers["Cache-Control"]).to eq("no-store")
  end

  it "sets Pragma: no-cache" do
    expect(last_response.headers["Pragma"]).to eq("no-cache")
  end
end
