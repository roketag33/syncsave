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

// saf is the driver of the Core over a documents provider. trial and
// providers are test applications (story 10.1): no player receives them.
include(":saf", ":trial", ":providers")
