// AGP 9 compile Kotlin sans plugin supplémentaire.
plugins { id("com.android.application") version "9.1.0" }

android {
    namespace = "com.tenezis.radiotest"
    compileSdk = 36
    ndkVersion = "28.2.13676358"
    defaultConfig {
        applicationId = "com.tenezis.radiotest"
        minSdk = 24
        targetSdk = 24
        versionCode = 2
        versionName = "0.2"
        ndk { abiFilters += "armeabi-v7a" } // la PNC360S est en 32 bits uniquement
        externalNativeBuild { cmake { arguments += "-DCMAKE_BUILD_TYPE=Release" } }
    }
    externalNativeBuild {
        cmake {
            path = file("src/main/cpp/CMakeLists.txt")
            version = "3.22.1"
        }
    }
    // App de diagnostic installée par ADB, jamais publiée sur le Play Store.
    lint { disable += "ExpiredTargetSdkVersion" }
}

dependencies { testImplementation("junit:junit:4.13.2") }
