plugins {
    id("com.android.library")
}

android {
    namespace = "app.syncsave.saf"
    compileSdk = 36
    defaultConfig {
        minSdk = 30
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    // Built by gomobile (.github/workflows/android.yml); the application that
    // uses this module packages it.
    compileOnly(files("../libs/syncsave.aar"))
}
