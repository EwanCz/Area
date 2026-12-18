# PROTOTYPE of the Android client build (ARE-178): turns this folder into an APK with no
# online build service. Debian, not Alpine: the Android build tools are glibc binaries.
FROM node:26.15.0-bookworm-slim AS build

# JDK 17 is the one the Expo documentation asks for (docs.expo.dev, "Install JDK").
# A pinned Debian package version breaks the build as soon as Debian replaces it.
# hadolint ignore=DL3008
RUN apt-get update \
    && apt-get install -y --no-install-recommends openjdk-17-jdk-headless unzip curl ca-certificates \
    && rm -rf /var/lib/apt/lists/*

ENV JAVA_HOME=/usr/lib/jvm/java-17-openjdk-amd64
ENV ANDROID_HOME=/opt/android-sdk
ENV PATH="${PATH}:${ANDROID_HOME}/cmdline-tools/latest/bin"

# The command line tools come from the download page of Android Studio. That page gives a
# link without a version and no checksum, so this step is not pinned.
RUN mkdir -p "${ANDROID_HOME}/cmdline-tools" \
    && curl -fsSL -o /tmp/cmdline-tools.zip https://dl.google.com/android/repository/commandlinetools-linux_latest.zip \
    && unzip -q /tmp/cmdline-tools.zip -d "${ANDROID_HOME}/cmdline-tools" \
    && mv "${ANDROID_HOME}/cmdline-tools/cmdline-tools" "${ANDROID_HOME}/cmdline-tools/latest" \
    && rm /tmp/cmdline-tools.zip

# Versions come from react-native 0.88.2 (gradle/libs.versions.toml: compileSdk 37,
# buildTools 37.0.0, ndkVersion 27.1.12297006) and its ReactAndroid/build.gradle.kts (cmake 3.30.5).
# Running sdkmanager --licenses accepts the Android SDK license for this image.
# `yes` ends with the exit code 141 (SIGPIPE) once its reader stops, so `pipefail` would fail
# this step.
# hadolint ignore=DL4006
RUN yes | sdkmanager --licenses > /dev/null \
    && sdkmanager "platform-tools" "platforms;android-37" "build-tools;37.0.0" "ndk;27.1.12297006" "cmake;3.30.5"

WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
# The generated API client is committed, like the web client's.
RUN npx expo prebuild --platform android --no-install
WORKDIR /app/android
# Only arm64: the target phone is arm64, and each added architecture multiplies the native build.
# --no-parallel and the in-process Kotlin compiler (kotlinlang.org, "Compiler execution strategy")
# aim at a lower peak memory (one JVM, one task at a time). With the project's parallel
# setting, the build daemon disappeared during R8 and lint inside a 5 GB container; memory was
# the suspected cause, not proven.
RUN ./gradlew assembleRelease -PreactNativeArchitectures=arm64-v8a \
    --no-daemon --no-parallel -Pkotlin.compiler.execution.strategy=in-process

FROM scratch AS apk
COPY --from=build /app/android/app/build/outputs/apk/release/app-release.apk /area.apk
