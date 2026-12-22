plugins {
    id("com.android.application")
}

android {
    namespace = "app.syncsave.trial"
    compileSdk = 36
    defaultConfig {
        applicationId = "app.syncsave.trial"
        minSdk = 30
        targetSdk = 36
        versionCode = 1
        versionName = "0"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    implementation(project(":saf"))
    implementation(files("../libs/syncsave.aar"))
    androidTestImplementation("androidx.test:runner:1.7.0")
    androidTestImplementation("androidx.test.ext:junit:1.3.0")
    androidTestImplementation("androidx.test.uiautomator:uiautomator:2.3.0")
}
