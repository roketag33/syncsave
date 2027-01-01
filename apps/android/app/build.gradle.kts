plugins {
    id("com.android.application")
}

// Given by the CI: gradle -PserviceUrl=... -PversionCode=... -PversionName=...
fun given(name: String, default: String) = providers.gradleProperty(name).orElse(default).get()

android {
    namespace = "app.syncsave.android"
    compileSdk = 36
    defaultConfig {
        applicationId = "app.syncsave"
        minSdk = 30
        targetSdk = 36
        versionCode = given("versionCode", "1").toInt()
        versionName = given("versionName", "0.1.0-dev")
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
        buildConfigField("String", "SERVICE_URL", "\"${given("serviceUrl", "")}\"")
        buildConfigField("boolean", "E2E", "false")
        // Compared with the version the Service publishes (story 10.7).
        buildConfigField("String", "RELEASE_VERSION", "\"${given("versionName", "0.1.0-dev")}\"")
        buildConfigField("boolean", "UPDATES", "false")
    }
    signingConfigs {
        // Public on purpose (keys/README): it lets one trial version update
        // another. It signs the .debug and .e2e identifiers only.
        getByName("debug") {
            storeFile = rootProject.file("keys/trial-not-secret.p12")
            storeType = "PKCS12"
            storePassword = "not-secret"
            keyAlias = "trial"
            keyPassword = "not-secret"
        }
    }
    buildTypes {
        // The published application (story 10.7). Built without a signature:
        // only release.yml holds its key (packaging/android).
        getByName("release") {
            ndk { abiFilters += "arm64-v8a" }
            buildConfigField("boolean", "UPDATES", "true")
        }
        // What a player installs by hand to try: consoles are arm64.
        getByName("debug") {
            applicationIdSuffix = ".debug"
            versionNameSuffix = "-debug"
            ndk { abiFilters += "arm64-v8a" }
        }
        // What the CI drives on its emulators, with its own Service.
        create("e2e") {
            initWith(getByName("debug"))
            applicationIdSuffix = ".e2e"
            versionNameSuffix = "-e2e"
            matchingFallbacks += "debug"
            ndk {
                abiFilters.clear()
                abiFilters += "x86_64"
            }
            buildConfigField("String", "SERVICE_URL", "\"http://127.0.0.1:8080\"")
            buildConfigField("boolean", "E2E", "true")
            buildConfigField("boolean", "UPDATES", "true")
        }
    }
    testBuildType = "e2e"
    buildFeatures {
        buildConfig = true
    }
    // The drawings of the site, from the program web/landing/art/draw.py.
    sourceSets.getByName("main").assets.srcDir("../../../web/landing/static/img")
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    // ./mobile alone, without mobiletest: built by .github/workflows/android.yml.
    implementation(files("../libs/app/syncsave.aar"))
    implementation(project(":saf"))
    testImplementation("junit:junit:4.13.2")
    androidTestImplementation("androidx.test:runner:1.7.0")
    androidTestImplementation("androidx.test.ext:junit:1.3.0")
    androidTestImplementation("androidx.test.uiautomator:uiautomator:2.3.0")
    androidTestImplementation("com.google.zxing:core:3.5.3")
}
