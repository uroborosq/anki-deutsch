pluginManagement {
    repositories {
        google()
        mavenCentral()
        gradlePluginPortal()
    }
}

dependencyResolutionManagement {
    repositoriesMode = RepositoriesMode.FAIL_ON_PROJECT_REPOS
    repositories {
        google()
        mavenCentral()
        // AnkiDroid publishes its API library only through JitPack.
        maven("https://jitpack.io") {
            content { includeGroup("com.github.ankidroid") }
        }
    }
}

rootProject.name = "anki-deutsch"
include(":app")
