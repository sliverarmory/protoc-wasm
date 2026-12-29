// WASI has no fork/exec. Delegate the same wire protocol to the Go host.
#include "google/protobuf/compiler/subprocess.h"

#include <cstdint>
#include <string>

#include "google/protobuf/message.h"

// Run one plugin synchronously. The host keeps the result until the guest
// provides a buffer, avoiding reentrant calls to the guest allocator.
extern "C" {
__attribute__((import_module("protoc"), import_name("run")))
int32_t RunPlugin(const char* argv, uint32_t argv_len, int32_t search_path,
                  const char* input, uint32_t input_len);
__attribute__((import_module("protoc"), import_name("read")))
void ReadPlugin(char* output, uint32_t output_len);
}

namespace google::protobuf::compiler {
Subprocess::Subprocess() = default;
Subprocess::~Subprocess() = default;

void Subprocess::Start(const std::string& program, SearchMode mode,
                       absl::Span<const std::string> args) {
  mode_ = mode;
  argv_ = program;
  for (const std::string& arg : args) {
    argv_ += '\0';
    argv_ += arg;
  }
}

bool Subprocess::Communicate(const Message& input, Message* output,
                             std::string* error) {
  std::string data;
  if (!input.SerializeToString(&data)) {
    *error = "Cannot serialize plugin request";
    return false;
  }
  const int32_t size = RunPlugin(argv_.data(), argv_.size(), mode_ == SEARCH_PATH,
                                 data.data(), data.size());
  // Negative lengths mean the reply contains a diagnostic.
  data.resize(size < 0 ? -static_cast<int64_t>(size) : size);
  ReadPlugin(data.data(), data.size());
  if (size < 0) {
    *error = data;
    return false;
  }
  if (!output->ParseFromString(data)) {
    *error = "Plugin returned an invalid CodeGeneratorResponse";
    return false;
  }
  return true;
}
}  // namespace google::protobuf::compiler
