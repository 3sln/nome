#include "nome.hpp"
#include <fstream>
#include <iterator>

int main() {
    std::ifstream input("invoice.html");
    if (!input) return 1;
    std::string source((std::istreambuf_iterator<char>(input)), {});
    nome::Config config;
    nome::Engine engine(config);
    auto pdf = engine.render(source, nome::Medium(794 * 64, 1123 * 64, 1123 * 64));
    std::ofstream output("out-cpp.pdf", std::ios::binary);
    output.write(reinterpret_cast<const char*>(pdf.data()), pdf.size());
    return output ? 0 : 1;
}
