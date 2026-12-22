plugins {
    id("com.android.application")
}

android {
    namespace = "app.syncsave.fakes"
    compileSdk = 36
    defaultConfig {
        applicationId = "app.syncsave.fakes"
        minSdk = 30
        targetSdk = 36
        versionCode = 1
        versionName = "0"
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}
