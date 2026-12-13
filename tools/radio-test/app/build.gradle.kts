// AGP 9 compile Kotlin sans plugin supplémentaire.
plugins { id("com.android.application") version "9.1.0" }

android {
    namespace = "com.tenezis.radiotest"
    compileSdk = 36
    defaultConfig {
        applicationId = "com.tenezis.radiotest"
        minSdk = 24 // PNC360S = Android 7.0
        targetSdk = 24
        versionCode = 1
        versionName = "0.1"
    }
    // App de diagnostic installée par ADB, jamais publiée sur le Play Store.
    lint { disable += "ExpiredTargetSdkVersion" }
}
