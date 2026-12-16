#include "nome.hpp"
#include <algorithm>
#include <fstream>
#include <iterator>
#include <stdexcept>

static std::string read(const char *path) {
    std::ifstream file(path);
    if (!file) throw std::runtime_error(path);
    return {std::istreambuf_iterator<char>(file), std::istreambuf_iterator<char>()};
}

struct Ledger : nome::Generator {
    std::ifstream rows{"ledger.tsv"};

    Ledger() {
        std::string header;
        if (!std::getline(rows, header)) throw std::runtime_error("missing ledger header");
    }

    std::optional<std::string> next(int32_t want) override {
        std::string chunk, line;
        for (int32_t i = 0; i < std::max(want, 1) && std::getline(rows, line); ++i) {
            chunk += "<tr><td>";
            for (char c : line) {
                switch (c) {
                    case '\t': chunk += "</td><td>"; break;
                    case '&': chunk += "&amp;"; break;
                    case '<': chunk += "&lt;"; break;
                    case '>': chunk += "&gt;"; break;
                    default: chunk += c; break;
                }
            }
            chunk += "</td></tr>\n";
        }
        if (rows.bad()) throw std::runtime_error("cannot read the next ledger record");
        return chunk.empty() ? std::nullopt : std::optional<std::string>(std::move(chunk));
    }

    void close() override {
        rows.clear();
        rows.close();
        if (rows.fail()) throw std::runtime_error("cannot close the ledger");
    }
};

int main() {
    const auto markup = read("frame.html");
    const std::string marker = "<!--rows-->";
    const auto slot = markup.find(marker);
    if (slot == std::string::npos) throw std::runtime_error("missing row slot");
    nome::Config config;
    config.generator("x-ledger", [&](nome::Context &) {
        return std::make_pair(nome::Frame{markup.substr(0, slot), markup.substr(slot + marker.size()), ""},
                              std::unique_ptr<nome::Generator>(new Ledger));
    });
    nome::Engine engine(config);
    const auto pdf = engine.render(read("index.html"), nome::Medium(794 * 64, 1123 * 64, 1123 * 64));
    std::ofstream out("out-cpp.pdf", std::ios::binary);
    out.write(reinterpret_cast<const char *>(pdf.data()), pdf.size());
    out.close();
    return out ? 0 : 1;
}
