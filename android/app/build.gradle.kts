plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

val calxVersionCodeProp = (project.findProperty("calxVersionCode") as? String)?.trim()?.toIntOrNull()
val calxVersionNameProp = (project.findProperty("calxVersionName") as? String)?.trim()?.takeIf { it.isNotEmpty() }

val keystoreFilePath = System.getenv("CALX_KEYSTORE_FILE")?.trim().orEmpty()
val keystorePasswordEnv = System.getenv("CALX_KEYSTORE_PASSWORD")?.trim().orEmpty()
val keyAliasEnv = System.getenv("CALX_KEY_ALIAS")?.trim().orEmpty()
val keyPasswordEnv = System.getenv("CALX_KEY_PASSWORD")?.trim().orEmpty()
val customKeystoreFile = keystoreFilePath.takeIf { it.isNotEmpty() }?.let(::file)
val hasCustomSigning = customKeystoreFile != null &&
    customKeystoreFile.isFile &&
    keystorePasswordEnv.isNotEmpty() &&
    keyAliasEnv.isNotEmpty() &&
    keyPasswordEnv.isNotEmpty()

android {
    namespace = "com.aumnertic.calx"
    compileSdk = 35

    defaultConfig {
        applicationId = "com.aumnertic.calx"
        minSdk = 26
        targetSdk = 35
        versionCode = calxVersionCodeProp ?: 30006
        versionName = calxVersionNameProp ?: "3.0.0-alpha.6"

        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
        vectorDrawables {
            useSupportLibrary = true
        }
    }

    signingConfigs {
        if (hasCustomSigning) {
            create("calxPersistent") {
                storeFile = customKeystoreFile
                storePassword = keystorePasswordEnv
                keyAlias = keyAliasEnv
                keyPassword = keyPasswordEnv
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro"
            )
            if (hasCustomSigning) {
                signingConfig = signingConfigs.getByName("calxPersistent")
            }
        }
        debug {
            applicationIdSuffix = ".debug"
            if (calxVersionNameProp == null) {
                versionNameSuffix = "-debug"
            }
            if (hasCustomSigning) {
                signingConfig = signingConfigs.getByName("calxPersistent")
            }
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    kotlinOptions {
        jvmTarget = "17"
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    testOptions {
        unitTests.isReturnDefaultValues = true
    }

    packaging {
        resources {
            excludes += "/META-INF/{AL2.0,LGPL2.1}"
        }
    }
}

dependencies {
    val composeBom = platform("androidx.compose:compose-bom:2024.12.01")
    implementation(composeBom)
    androidTestImplementation(composeBom)

    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.8.7")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.8.7")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.8.7")
    implementation("androidx.activity:activity-compose:1.9.3")

    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-graphics")
    implementation("androidx.compose.ui:ui-tooling-preview")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")

    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0")
    implementation("androidx.work:work-runtime-ktx:2.10.0")

    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20240303")
    debugImplementation("androidx.compose.ui:ui-tooling")
}
