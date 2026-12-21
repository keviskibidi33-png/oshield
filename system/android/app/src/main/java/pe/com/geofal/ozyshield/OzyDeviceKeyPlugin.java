package pe.com.geofal.ozyshield;

import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;

import androidx.annotation.NonNull;
import androidx.biometric.BiometricManager;
import androidx.biometric.BiometricPrompt;
import androidx.core.content.ContextCompat;
import androidx.fragment.app.FragmentActivity;

import com.getcapacitor.JSObject;
import com.getcapacitor.Plugin;
import com.getcapacitor.PluginCall;
import com.getcapacitor.PluginMethod;
import com.getcapacitor.annotation.CapacitorPlugin;

import java.nio.charset.StandardCharsets;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.KeyStore;
import java.security.PrivateKey;
import java.security.PublicKey;
import java.security.Signature;
import java.security.spec.ECGenParameterSpec;

@CapacitorPlugin(name = "OzyDeviceKey")
public class OzyDeviceKeyPlugin extends Plugin {
    private static final String KEY_ALIAS = "ozyshield_approval_key";
    private static final String KEYSTORE_PROVIDER = "AndroidKeyStore";

    @PluginMethod
    public void ensureKeyPair(PluginCall call) {
        try {
            KeyStore ks = KeyStore.getInstance(KEYSTORE_PROVIDER);
            ks.load(null);
            PublicKey pub;
            if (ks.containsAlias(KEY_ALIAS)) {
                pub = ks.getCertificate(KEY_ALIAS).getPublicKey();
            } else {
                KeyPairGenerator kpg = KeyPairGenerator.getInstance(
                        KeyProperties.KEY_ALGORITHM_EC, KEYSTORE_PROVIDER);
                KeyGenParameterSpec spec = new KeyGenParameterSpec.Builder(
                        KEY_ALIAS,
                        KeyProperties.PURPOSE_SIGN)
                        .setAlgorithmParameterSpec(new ECGenParameterSpec("secp256r1"))
                        .setDigests(KeyProperties.DIGEST_SHA256)
                        .setUserAuthenticationRequired(true)
                        .build();
                kpg.initialize(spec);
                KeyPair kp = kpg.generateKeyPair();
                pub = kp.getPublic();
            }
            String pem = toPublicKeyPEM(pub.getEncoded());
            JSObject ret = new JSObject();
            ret.put("publicKeyPem", pem);
            call.resolve(ret);
        } catch (Exception e) {
            call.reject("Keystore generation failed: " + e.getMessage(), e);
        }
    }

    @PluginMethod
    public void signPayload(PluginCall call) {
        String payload = call.getString("payload");
        if (payload == null || payload.isEmpty()) {
            call.reject("Missing payload");
            return;
        }
        FragmentActivity activity = getActivity();
        if (activity == null) {
            call.reject("No active Android activity");
            return;
        }

        try {
            KeyStore ks = KeyStore.getInstance(KEYSTORE_PROVIDER);
            ks.load(null);
            PrivateKey priv = (PrivateKey) ks.getKey(KEY_ALIAS, null);
            if (priv == null) {
                call.reject("Approval key not enrolled in Keystore");
                return;
            }
            Signature sig = Signature.getInstance("SHA256withECDSA");
            sig.initSign(priv);

            BiometricPrompt.CryptoObject cryptoObj = new BiometricPrompt.CryptoObject(sig);
            BiometricPrompt.PromptInfo promptInfo = new BiometricPrompt.PromptInfo.Builder()
                    .setTitle("Aprobar acción OzyShield")
                    .setSubtitle("Confirma con tu biometría para firmar la remediación")
                    .setAllowedAuthenticators(
                            BiometricManager.Authenticators.BIOMETRIC_STRONG)
                    .setNegativeButtonText("Cancelar")
                    .build();

            activity.runOnUiThread(() -> {
                BiometricPrompt prompt = new BiometricPrompt(
                        activity,
                        ContextCompat.getMainExecutor(activity),
                        new BiometricPrompt.AuthenticationCallback() {
                            @Override
                            public void onAuthenticationSucceeded(@NonNull BiometricPrompt.AuthenticationResult result) {
                                try {
                                    Signature unlocked = result.getCryptoObject().getSignature();
                                    byte[] rawBytes = payload.getBytes(StandardCharsets.UTF_8);
                                    unlocked.update(rawBytes);
                                    byte[] derSig = unlocked.sign();

                                    JSObject ret = new JSObject();
                                    ret.put("payloadB64", Base64.encodeToString(rawBytes, Base64.NO_WRAP));
                                    ret.put("sigB64", Base64.encodeToString(derSig, Base64.NO_WRAP));
                                    call.resolve(ret);
                                } catch (Exception ex) {
                                    call.reject("Hardware signing failed: " + ex.getMessage(), ex);
                                }
                            }

                            @Override
                            public void onAuthenticationError(int errorCode, @NonNull CharSequence errString) {
                                call.reject("Biometric error: " + errString);
                            }

                            @Override
                            public void onAuthenticationFailed() {
                                // BiometricPrompt handles retry UI until canceled/locked
                            }
                        });
                prompt.authenticate(promptInfo, cryptoObj);
            });
        } catch (Exception e) {
            call.reject("Failed to initialize biometric signature: " + e.getMessage(), e);
        }
    }

    private static String toPublicKeyPEM(byte[] spkiDer) {
        String b64 = Base64.encodeToString(spkiDer, Base64.NO_WRAP);
        StringBuilder sb = new StringBuilder("-----BEGIN PUBLIC KEY-----\n");
        for (int i = 0; i < b64.length(); i += 64) {
            sb.append(b64, i, Math.min(i + 64, b64.length())).append('\n');
        }
        sb.append("-----END PUBLIC KEY-----\n");
        return sb.toString();
    }
}
