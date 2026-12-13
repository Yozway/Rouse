// The Go core (Hub + agent) comes in as libs/rouse.aar, built with:
//   gomobile bind -target=android/arm64,android/arm -androidapi 26 -javapkg dev.rouse.core -o android/app/libs/rouse.aar ./internal/mobile
// (`make android` does both steps.)
plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

val roVersion: String = (System.getenv("ROUSE_VERSION") ?: "0.0.0-dev").removePrefix("v")

android {
    namespace = "dev.rouse.app"
    compileSdk = 35
    defaultConfig {
        applicationId = "dev.rouse.app"
        minSdk = 26
        targetSdk = 35
        versionName = roVersion
        versionCode = (System.getenv("ROUSE_VERSION_CODE") ?: "1").toInt()
    }
    signingConfigs {
        // Release builds are signed with a key from CI secrets when present; otherwise debug-signed (unsigned builds were chosen).
        create("release") {
            val ks = System.getenv("ANDROID_KEYSTORE")
            if (ks != null && file(ks).exists()) {
                storeFile = file(ks)
                storePassword = System.getenv("ANDROID_KEYSTORE_PASSWORD")
                keyAlias = System.getenv("ANDROID_KEY_ALIAS")
                keyPassword = System.getenv("ANDROID_KEY_PASSWORD")
            }
        }
    }
    buildTypes {
        release {
            isMinifyEnabled = false
            signingConfig = if (System.getenv("ANDROID_KEYSTORE") != null) signingConfigs.getByName("release") else signingConfigs.getByName("debug")
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
    buildFeatures { compose = true; buildConfig = true }
    packaging { jniLibs { useLegacyPackaging = true } }
}

dependencies {
    implementation(fileTree(mapOf("dir" to "libs", "include" to listOf("*.aar"))))
    implementation(platform("androidx.compose:compose-bom:2024.12.01"))
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")
    implementation("androidx.compose.ui:ui")
    implementation("androidx.activity:activity-compose:1.9.3")
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.8.7")
    implementation("androidx.webkit:webkit:1.12.1")
    // QR: zxing (Apache-2.0) for scanning and drawing codes.
    implementation("com.journeyapps:zxing-android-embedded:4.3.0")
    implementation("com.google.zxing:core:3.5.3")
}
