plugins {
    id("com.android.application")
}

// Stands for the emulators of the players in the tests of the application
// (stories 10.4 and 10.2): their packages, their names, for melonDS the names
// of its screens, and, for those that have one, a
// documents provider with their authority and their ids. Nothing of them is
// copied; only the emulators of the CI receive these applications.
android {
    namespace = "app.syncsave.emulators"
    compileSdk = 36
    defaultConfig {
        minSdk = 30
        targetSdk = 36
        versionCode = 1
        versionName = "0"
    }
    flavorDimensions += "emulator"
    productFlavors {
        for ((flavor, id) in listOf(
            "melonds" to "me.magnum.melonds",
            "retroplay" to "com.retroarch",
            "retrosite" to "com.retroarch.aarch64",
            "eden" to "dev.eden.eden_emulator",
        )) create(flavor) {
            dimension = "emulator"
            applicationId = id
            // melonDS 2.0.1: the versions before 1.7.0 open no game by its path.
            if (flavor == "melonds") versionCode = 40
        }
    }
    sourceSets.getByName("main").kotlin.srcDir("../providers/src/main/kotlin")
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}
