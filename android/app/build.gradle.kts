import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
}

// Release signing lives outside git: android/keystore.properties with
// storeFile, storePassword, keyAlias and keyPassword. Without it the release
// build still works but produces unsigned APKs.
val keystore = Properties().apply {
    val file = rootProject.file("keystore.properties")
    if (file.exists()) file.inputStream().use(::load)
}

// Per-ABI APKs only for release builds, so the debug APK keeps its one
// well-known name (app-debug.apk).
val releaseBuild = gradle.startParameter.taskNames.any { it.contains("Release", ignoreCase = true) }

android {
    namespace = "io.github.uroborosq.ankideutsch"
    // Pinned to what the Arch SDK packages install into /opt/android-sdk, so
    // the build never tries to download SDK components into a root-owned dir.
    compileSdk {
        version = release(37) { minorApiLevel = 2 }
    }
    buildToolsVersion = "37.0.0"

    defaultConfig {
        applicationId = "io.github.uroborosq.ankideutsch"
        minSdk = 24 // matches -androidapi 24 in `task mobile:aar`
        targetSdk = 37
        // A release passes -PversionName/-PversionCode (derived from the git
        // tag). Android only installs an update over an older version when
        // versionCode grew and the signing key is the same.
        versionCode = (findProperty("versionCode") as String?)?.toInt() ?: 1
        versionName = (findProperty("versionName") as String?) ?: "0.0.0-dev"
    }

    signingConfigs {
        if (keystore.isNotEmpty()) {
            create("release") {
                storeFile = rootProject.file(keystore.getProperty("storeFile"))
                storePassword = keystore.getProperty("storePassword")
                keyAlias = keystore.getProperty("keyAlias")
                keyPassword = keystore.getProperty("keyPassword")
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.findByName("release")
        }
    }

    // The Go core is ~20 MB per ABI: ship one APK per ABI (phones want
    // arm64-v8a) plus a universal one.
    splits {
        abi {
            isEnable = releaseBuild
            reset()
            include("arm64-v8a", "armeabi-v7a", "x86_64", "x86")
            isUniversalApk = true
        }
    }

    buildFeatures {
        compose = true
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    // The Go core (gomobile bind); see `task android:aar`.
    implementation(files("libs/ankideutsch.aar"))
    implementation("com.github.ankidroid:Anki-Android:api-v1.1.0")

    implementation(platform("androidx.compose:compose-bom:2026.09.00"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.ui:ui-tooling-preview")
    implementation("androidx.activity:activity-compose:1.13.0")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.11.1")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.11.0")

    testImplementation("junit:junit:4.13.2")
    testImplementation("org.jetbrains.kotlinx:kotlinx-coroutines-test:1.11.0")
    // android.jar only stubs org.json; unit tests need a real one.
    testImplementation("org.json:json:20240303")
}
