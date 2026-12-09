#!/bin/sh
# Builds Pinky's Go core for the Android app (docs/notes/android-app.md):
# internal/standalone/libcore as libpinkycore.so for arm64 with the Android
# NDK, with -tags play, into android/companion/app/build/go/jniLibs: a core
# that does tasks by fixed steps only and holds no AI model's client
# (internal/pilot/model_flow.go). Then builds the debug APK, which runs
# tasks on the phone itself.
#
#	scripts/androidcore.sh          # the core, then the debug APK
#	scripts/androidcore.sh core     # only the core
#
# The core is arm64 only. Android installs an APK with native code only on
# phones that run one of its ABIs, so the APK also carries a tiny empty
# library, libpinkystub.so, for armeabi-v7a (32-bit-only phones) and
# x86_64 (emulators): there Pinky works with a computer, and the core,
# which is not there, does not load.
#
# The core also carries llama.cpp (MIT), built here from a pinned tag, which
# runs the small reading model on the phone (internal/llm). The model is not
# in the APK: the core downloads it once, on Wi-Fi. GUIDE_LLAMA=off builds
# the core without it.
#
# Needs the Android SDK with an NDK (Android Studio's SDK Manager), cmake,
# git and a JDK.
set -eu
cd "$(dirname "$0")/.."

ANDROID_HOME=${ANDROID_HOME:-$HOME/Library/Android/sdk}
JAVA_HOME=${JAVA_HOME:-/Applications/Android Studio.app/Contents/jbr/Contents/Home}
export ANDROID_HOME JAVA_HOME
NDK=${ANDROID_NDK_HOME:-$(ls -d "$ANDROID_HOME"/ndk/* 2>/dev/null | sort -V | tail -1)}
[ -d "$NDK" ] || { echo "androidcore: no Android NDK under $ANDROID_HOME/ndk" >&2; exit 1; }
host=$(uname -s | tr '[:upper:]' '[:lower:]')-x86_64 # the NDK ships x86_64 hosts only; Apple silicon runs them
bin="$NDK/toolchains/llvm/prebuilt/$host/bin"

version=$(git describe --tags --always --dirty 2>/dev/null || echo dev)

# The stand-ins for the other ABIs: one empty function, no libc.
src=$(mktemp "${TMPDIR:-/tmp}/pinkystub.XXXXXX")
trap 'rm -f "$src"' EXIT
echo 'void pinky_no_core(void) {}' >"$src"

# llama.cpp, pinned: the tag and its commit.
LLAMA_TAG=b13046
LLAMA_COMMIT=90cbf22
llama_dir=android/companion/app/build/llama.cpp

# llama builds llama.cpp's static libraries for arm64 Android, once per tag.
llama() {
	llama_src=$llama_dir/$LLAMA_TAG
	llama_out=$llama_src/build-android
	[ -f "$llama_out/src/libllama.a" ] && return
	if [ ! -d "$llama_src/.git" ]; then
		rm -rf "$llama_src"
		git clone --quiet --depth 1 --branch "$LLAMA_TAG" https://github.com/ggml-org/llama.cpp "$llama_src"
	fi
	got=$(git -C "$llama_src" rev-parse --short=7 HEAD)
	[ "$got" = "$LLAMA_COMMIT" ] || { echo "androidcore: llama.cpp $LLAMA_TAG is $got, want $LLAMA_COMMIT" >&2; exit 1; }
	cmake -S "$llama_src" -B "$llama_out" -DCMAKE_TOOLCHAIN_FILE="$NDK/build/cmake/android.toolchain.cmake" \
		-DANDROID_ABI=arm64-v8a -DANDROID_PLATFORM=android-29 -DCMAKE_BUILD_TYPE=Release \
		-DCMAKE_POSITION_INDEPENDENT_CODE=ON -DBUILD_SHARED_LIBS=OFF -DGGML_NATIVE=OFF -DGGML_OPENMP=OFF \
		-DLLAMA_CURL=OFF -DLLAMA_BUILD_TESTS=OFF -DLLAMA_BUILD_EXAMPLES=OFF -DLLAMA_BUILD_TOOLS=OFF \
		-DLLAMA_BUILD_SERVER=OFF -DCMAKE_SHARED_LINKER_FLAGS=-Wl,-z,max-page-size=16384 >/dev/null
	cmake --build "$llama_out" --config Release --target llama -j "$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4)" >/dev/null
}

# cxx_check fails the build when the core still needs C++ runtime symbols:
# Android has no libc++ for it to find, so the app would not start
# ("cannot locate symbol _ZTISt13runtime_error"). Go links with the C
# driver, which ignores -static-libstdc++, so llama.cpp's C++ runtime is
# linked by name above (-lc++_static -lc++abi). Weak symbols and the
# __cxa_ ones that Android's libc has are fine.
cxx_check() {
	missing=$("$bin/llvm-nm" -D --undefined-only "$1" | awk '$1 == "U" { sub(/@.*/, "", $2); print $2 }' |
		grep -E '^(_Z|__cxa_|__gxx_)' | grep -vE '^__cxa_(atexit|finalize|thread_atexit_impl)$' || true)
	if [ -n "$missing" ]; then
		echo "androidcore: $1 needs C++ symbols that Android does not have:" >&2
		echo "$missing" | head -20 >&2
		exit 1
	fi
}

# core <folder> [go build tags]: the core and the stand-ins into one
# folder of jniLibs.
core() {
	libs=$1
	tags=${2:-}
	mkdir -p "$libs/arm64-v8a"
	cflags= ldflags=
	if [ "${GUIDE_LLAMA:-on}" != off ]; then
		llama
		llama_src=$(cd "$llama_dir/$LLAMA_TAG" && pwd)
		tags="$tags llm"
		cflags="-I$llama_src/include -I$llama_src/ggml/include"
		ldflags="-L$llama_src/build-android/src -L$llama_src/build-android/ggml/src -lllama -lggml -lggml-cpu -lggml-base -lc++_static -lc++abi -lm"
	fi
	# Android 15 and later warn about libraries not aligned to 16 KB pages.
	CGO_CFLAGS="$cflags" CGO_LDFLAGS="$ldflags" CGO_ENABLED=1 GOOS=android GOARCH=arm64 CC="$bin/aarch64-linux-android29-clang" \
		go build -trimpath -buildmode=c-shared -tags "$tags" \
		-ldflags "-s -w -X main.version=$version -extldflags=-Wl,-z,max-page-size=16384" \
		-o "$libs/arm64-v8a/libpinkycore.so" ./internal/standalone/libcore
	rm -f "$libs/arm64-v8a/libpinkycore.h"
	cxx_check "$libs/arm64-v8a/libpinkycore.so"
	for t in armeabi-v7a:armv7a-linux-androideabi29 x86_64:x86_64-linux-android29; do
		abi=${t%%:*}
		mkdir -p "$libs/$abi"
		"$bin/${t#*:}-clang" -x c -shared -nostdlib -s -Wl,-z,max-page-size=16384 \
			-o "$libs/$abi/libpinkystub.so" "$src"
	done
	ls -l "$libs"/*/*.so
}
core android/companion/app/build/go/jniLibs play

[ "${1:-}" = core ] && exit 0
android/companion/gradlew --quiet -p android/companion assembleDebug
ls -l android/companion/app/build/outputs/apk/debug/*.apk
