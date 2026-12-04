import groovy.json.JsonSlurper
import java.io.File

plugins {
    id("com.android.application")
}

// versionName is Pinky's version (cmd/pinky/mygo.json), or for a dev build
// the git tag (below). versionCode is the
// number of commits up to the latest one that changed the companion (this
// Gradle project, android/companion), so it moves only when the app does:
// a Pinky release that leaves the companion alone bundles the same build,
// and a phone where Pinky cannot install over USB has nothing new to
// install by hand. The Go driver calls the installed app outdated when its
// versionCode is lower than the bundled APK's. -Ppinky.versionCode=N
// overrides the count.
//
// "Changed" counts every commit whose android/companion differs from any of
// its parents (git's --full-history), merges included, and the latest is
// the one with the most commits behind it among those that no other one
// follows (merge-base --independent). So whenever the companion differs
// between two builds, the later build's count is higher than every commit
// behind the earlier one, the earlier build's versionCode with them, and a
// branch that changed the companion before merging main still lands above
// every release made on main meanwhile. Until 2026-11-10 versionCode was the
// count of all commits (git rev-list --count HEAD); the commit that made the
// change is itself a companion change, so it, and every build after it,
// counts above every build of before.
fun git(vararg args: String): String? = try {
    val out = providers.exec {
        commandLine("git", *args)
        isIgnoreExitValue = true
    }
    if (out.result.get().exitValue == 0) out.standardOutput.asText.get().trim() else null
} catch (_: Exception) {
    null
}

// Guide's releases are tags (v0.5.1) while mygo.json stays at 0.0.0-dev:
// a build of a tag is named after it, a build after one after the tag and
// the commits since ("0.5.1-2-gabc1234"), so the app and the screens it
// sends say which build it is.
val companionVersionName: String = providers
    .fileContents(rootProject.layout.projectDirectory.file("../../cmd/pinky/mygo.json"))
    .asText
    .map { (JsonSlurper().parseText(it) as Map<*, *>)["version"] as String }
    .get()
    .let { v ->
        if (v != "0.0.0-dev") v
        else git("describe", "--tags", "--match", "v[0-9]*")?.takeIf { it.isNotEmpty() }?.removePrefix("v") ?: v
    }

val companionVersionCode: Int = providers.gradleProperty("pinky.versionCode").orNull?.toInt() ?: run {
    if (git("rev-parse", "--is-shallow-repository") == "true") {
        throw GradleException(
            "android/companion: versionCode counts commits, but this clone is shallow. " +
                "Fetch the whole history (git fetch --unshallow, or fetch-depth: 0 for actions/checkout) " +
                "or pass -Ppinky.versionCode=N.",
        )
    }
    val cannot = "android/companion: cannot count commits with git; pass -Ppinky.versionCode=N."
    val dir = rootProject.layout.projectDirectory.asFile.path
    fun lines(out: String?) = out?.lines()?.filter { it.isNotBlank() }.orEmpty()
    val changes = lines(git("-C", dir, "rev-list", "--full-history", "HEAD", "--", "."))
    if (changes.isEmpty()) {
        throw GradleException(cannot)
    }
    val latest = lines(git("-C", dir, "merge-base", "--independent", *changes.toTypedArray()))
    if (latest.isEmpty()) {
        throw GradleException(cannot)
    }
    latest.maxOf { git("rev-list", "--count", it)?.toIntOrNull() ?: throw GradleException(cannot) }
}

// Release builds are signed with Pinky's private release key, which only
// the release workflow has (GitHub secrets, see docs/RELEASING.md): Android
// installs an update only when it is signed with the installed app's key,
// so nobody else can sign an update of a released Companion. The workflow
// passes the keystore's path and password in these variables; a release
// build without them stops. Builds until 2026-11-08 were all signed with
// a key that was committed here, and so is public: Pinky replaces them.
val releaseKeystore: Provider<String> = providers.environmentVariable("PINKY_COMPANION_KEYSTORE")
val releaseKeystorePassword: Provider<String> = providers.environmentVariable("PINKY_COMPANION_KEYSTORE_PASSWORD")
val releaseKeyAlias: Provider<String> = providers.environmentVariable("PINKY_COMPANION_KEY_ALIAS").orElse("pinky-companion")

android {
    namespace = "app.pinky.companion"
    compileSdk {
        version = release(36) {
            minorApiLevel = 1
        }
    }

    defaultConfig {
        applicationId = "app.pinky.companion"
        minSdk = 29
        targetSdk = 36
        versionCode = companionVersionCode
        versionName = companionVersionName
        // SOCKET_NAME, the abstract socket the service listens on, and
        // CORE_SOCKET, that of Guide's Go core for its own screens
        // (internal/standalone/control.go), are set per variant below
        // (androidComponents): abstract sockets are one namespace for the
        // whole phone, so each build that can sit beside another has its own.
    }

    // One build: tasks run by fixed steps (internal/flow), with no AI model
    // and nothing to sign in to; no self-updates; the accessibility disclosure
    // (ConsentActivity) before the service can be turned on
    // (docs/PLAY_COMPLIANCE.md).

    // Guide's Go core (libpinkycore.so, internal/standalone/libcore), which
    // runs tasks on the phone itself: scripts/androidcore.sh builds it, with
    // -tags play so that it holds no AI model's client
    // (internal/pilot/model_flow.go), into build/go/jniLibs, for arm64, with a tiny stand-in for armeabi-v7a and
    // x86_64 so that one APK installs on every phone. Both build types carry
    // it when it was built; a release always does (scripts/dist.sh checks),
    // and runs tasks on the phone only once on_phone_ui is on there
    // (docs/notes/android-app.md).
    sourceSets {
        getByName("main") {
            jniLibs.srcDirs("build/go/jniLibs")
        }
    }

    signingConfigs {
        create("release") {
            if (releaseKeystore.isPresent) {
                storeFile = file(releaseKeystore.get())
                storePassword = releaseKeystorePassword.orNull
                keyAlias = releaseKeyAlias.get()
                // PKCS12 keystores keep the key under the store's password.
                keyPassword = releaseKeystorePassword.orNull
            }
        }
    }

    buildTypes {
        debug {
            // Builds from the source (make companion, which make app
            // bundles): an application id of their own, so that they never
            // install as an update of a released Companion and can sit
            // beside one, signed with the machine's own debug key
            // (~/.android/debug.keystore), which Android Studio's tools
            // create.
            applicationIdSuffix = ".dev"
        }
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"))
            signingConfig = signingConfigs.getByName("release")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        buildConfig = true
    }
}

// A release build without the release key would come out unsigned, or be
// signed with something else by mistake: stop instead.
tasks.configureEach {
    if (name.startsWith("pre") && name.endsWith("ReleaseBuild")) {
        val keystore = releaseKeystore
        val password = releaseKeystorePassword
        doFirst {
            if (!keystore.isPresent || !password.isPresent) {
                throw GradleException(
                    "android/companion: a release build is signed with Pinky's release key; set " +
                        "PINKY_COMPANION_KEYSTORE and PINKY_COMPANION_KEYSTORE_PASSWORD (the release workflow does). " +
                        "Builds from the source are debug builds: ./gradlew assembleDebug (make companion).",
                )
            }
            if (!File(keystore.get()).isFile) {
                throw GradleException("android/companion: PINKY_COMPANION_KEYSTORE names no file")
            }
        }
    }
}

/**
 * Writes assets/pinky-companion.json with the version, so that Pinky can
 * read the version of an APK it bundles without the Android SDK: the APK
 * is a zip file.
 */
abstract class CompanionVersionAsset : DefaultTask() {
    @get:Input
    abstract val applicationId: Property<String>

    @get:Input
    abstract val versionName: Property<String>

    @get:Input
    abstract val versionCode: Property<Int>

    @get:OutputDirectory
    abstract val outputDir: DirectoryProperty

    @TaskAction
    fun write() {
        val dir = outputDir.get().asFile
        dir.mkdirs()
        fun quote(v: String) = "\"" + v.replace("\\", "\\\\").replace("\"", "\\\"") + "\""
        dir.resolve("pinky-companion.json").writeText(
            "{\"package\":${quote(applicationId.get())},\"version_name\":${quote(versionName.get())}," +
                "\"version_code\":${versionCode.get()}}\n",
        )
    }
}

// One per variant: the debug build's package is app.pinky.companion.dev.
androidComponents {
    onVariants { variant ->
        val asset = tasks.register<CompanionVersionAsset>("${variant.name}CompanionVersionAsset") {
            applicationId.set(variant.applicationId)
            versionName.set(companionVersionName)
            versionCode.set(companionVersionCode)
            outputDir.set(layout.buildDirectory.dir("generated/pinky/${variant.name}/assets"))
        }
        variant.sources.assets?.addGeneratedSourceDirectory(asset, CompanionVersionAsset::outputDir)
        // pinky_companion and pinky_core for the release, which Guide on a
        // computer knows (internal/driver/android/companion); _dev after a
        // debug build's.
        val suffix = if (variant.buildType == "debug") "_dev" else ""
        variant.buildConfigFields?.put(
            "SOCKET_NAME",
            com.android.build.api.variant.BuildConfigField("String", "\"pinky_companion$suffix\"", "the service's socket"),
        )
        variant.buildConfigFields?.put(
            "CORE_SOCKET",
            com.android.build.api.variant.BuildConfigField("String", "\"pinky_core$suffix\"", "the core's socket"),
        )
    }
}

dependencies {
    // Unit tests of the plain Kotlin rules (app/src/test): no phone needed.
    testImplementation("junit:junit:4.13.2")
    // org.json as Android has it, for the rules that read the core's JSON.
    testImplementation("org.json:json:20180813")
}
