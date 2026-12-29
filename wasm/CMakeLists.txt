cmake_minimum_required(VERSION 3.20)
project(protoc_wasm LANGUAGES C CXX)
if(NOT WASI)
  message(FATAL_ERROR "Use the WASI SDK toolchain")
endif()
set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)
add_compile_options(-Oz -fno-exceptions -flto "$<$<COMPILE_LANGUAGE:CXX>:-fno-rtti>"
  "-ffile-prefix-map=${CMAKE_SOURCE_DIR}=wasm"
  "-ffile-prefix-map=${CMAKE_BINARY_DIR}=build"
  "-ffile-prefix-map=${CMAKE_SYSROOT}=sysroot")
add_compile_definitions(_WASI_EMULATED_SIGNAL _WASI_EMULATED_GETPID)
set(ABSL_PROPAGATE_CXX_STD ON CACHE BOOL "")
set(protobuf_INSTALL OFF CACHE BOOL "")
set(protobuf_LOCAL_DEPENDENCIES_ONLY ON CACHE BOOL "")
set(protobuf_WITH_ZLIB OFF CACHE BOOL "")
set(protobuf_DISABLE_RTTI ON CACHE BOOL "")
add_subdirectory("${CMAKE_BINARY_DIR}/abseil" absl-build EXCLUDE_FROM_ALL)
add_subdirectory("${CMAKE_BINARY_DIR}/protobuf" protobuf-build EXCLUDE_FROM_ALL)
target_sources(protoc PRIVATE wasi_stubs.cc)
target_link_libraries(protoc wasi-emulated-signal wasi-emulated-getpid)
target_link_options(protoc PRIVATE -Oz -flto -Wl,--strip-all -Wl,-z,stack-size=8388608)
set_target_properties(protoc PROPERTIES RUNTIME_OUTPUT_DIRECTORY "${CMAKE_BINARY_DIR}" SUFFIX ".wasm")

# upb (used by the Rust generator) supports a WASM build without setjmp.
target_compile_definitions(libupb PUBLIC WASM_WAMR)
target_include_directories(libupb BEFORE PUBLIC "${CMAKE_CURRENT_SOURCE_DIR}/upb")
