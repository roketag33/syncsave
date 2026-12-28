pluginManagement {
    repositories {
        google()
        mavenCentral()
    }
}

dependencyResolutionManagement {
    repositoriesMode = RepositoriesMode.FAIL_ON_PROJECT_REPOS
    repositories {
        google()
        mavenCentral()
    }
}

rootProject.name = "syncsave-android"

// app is the application of the players (story 10.3). saf is the driver of
// the Core over a documents provider. trial and
// providers are test applications (story 10.1), emulators the ones that stand
// for the emulators of the players (story 10.4): no player receives them.
include(":app", ":saf", ":trial", ":providers", ":emulators")
