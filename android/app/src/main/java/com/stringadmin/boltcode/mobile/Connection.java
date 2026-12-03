package com.stringadmin.boltcode.mobile;

import android.util.Base64;

import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.io.UnsupportedEncodingException;
import java.net.Proxy;
import java.net.URL;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.security.cert.CertificateException;
import java.security.cert.X509Certificate;

import javax.net.ssl.HttpsURLConnection;
import javax.net.ssl.SSLContext;
import javax.net.ssl.SSLSocketFactory;
import javax.net.ssl.TrustManager;
import javax.net.ssl.X509TrustManager;

final class Connection {
    final String code;
    private final String endpoint;
    private final String token;
    private final SSLSocketFactory sockets;

    Connection(String raw) throws GeneralSecurityException {
        code = raw.trim();
        String[] fields = code.split(":", -1);
        if (fields.length != 6 || !fields[0].equals("boltcode") || !fields[1].equals("v1") ||
                !lanHost(fields[2]) || !fields[3].matches("[0-9]{1,5}") ||
                !fields[4].matches("[A-Za-z0-9_-]{43}") || !fields[5].matches("[A-Za-z0-9_-]{43}")) {
            throw new IllegalArgumentException("配对码无效");
        }
        int port = Integer.parseInt(fields[3]);
        if (port < 1 || port > 65535) throw new IllegalArgumentException("配对码无效");
        endpoint = "https://" + fields[2] + ":" + port;
        token = fields[5];
        byte[] expected = Base64.decode(fields[4], Base64.URL_SAFE | Base64.NO_WRAP | Base64.NO_PADDING);
        SSLContext tls = SSLContext.getInstance("TLS");
        tls.init(null, new TrustManager[] { new X509TrustManager() {
            @Override public void checkClientTrusted(X509Certificate[] chain, String authType) throws CertificateException {
                throw new CertificateException("Client certificates are not used");
            }

            @Override public void checkServerTrusted(X509Certificate[] chain, String authType) throws CertificateException {
                if (chain == null || chain.length != 1) throw new CertificateException("Invalid pairing certificate");
                chain[0].checkValidity();
                try {
                    byte[] actual = MessageDigest.getInstance("SHA-256").digest(chain[0].getEncoded());
                    if (!MessageDigest.isEqual(expected, actual)) throw new CertificateException("Pairing certificate changed");
                } catch (GeneralSecurityException e) {
                    throw new CertificateException(e);
                }
            }

            @Override public X509Certificate[] getAcceptedIssuers() { return new X509Certificate[0]; }
        } }, null);
        sockets = tls.getSocketFactory();
    }

    private static boolean lanHost(String host) {
        if (!host.matches("[0-9]{1,3}(\\.[0-9]{1,3}){3}")) return false;
        int[] parts = new int[4];
        String[] segments = host.split("\\.");
        for (int i = 0; i < parts.length; i++) {
            parts[i] = Integer.parseInt(segments[i]);
            if (parts[i] > 255 || !segments[i].equals(Integer.toString(parts[i]))) return false;
        }
        return parts[0] == 10 || parts[0] == 127 ||
                (parts[0] == 172 && parts[1] >= 16 && parts[1] <= 31) ||
                (parts[0] == 192 && parts[1] == 168);
    }

    static String id() {
        byte[] value = new byte[16];
        new SecureRandom().nextBytes(value);
        return Base64.encodeToString(value, Base64.URL_SAFE | Base64.NO_WRAP | Base64.NO_PADDING);
    }

    static String encode(String value) {
        try {
            return URLEncoder.encode(value, "UTF-8");
        } catch (UnsupportedEncodingException e) {
            throw new AssertionError(e);
        }
    }

    JSONObject call(String path, JSONObject body) throws Exception {
        HttpsURLConnection http = (HttpsURLConnection) new URL(endpoint + "/v1/" + path).openConnection(Proxy.NO_PROXY);
        http.setSSLSocketFactory(sockets);
        http.setInstanceFollowRedirects(false);
        http.setConnectTimeout(3800);
        http.setReadTimeout(11000);
        http.setRequestProperty("Authorization", "Bearer " + token);
        try {
            if (body != null) {
                byte[] bytes = body.toString().getBytes(StandardCharsets.UTF_8);
                http.setRequestMethod("POST");
                http.setDoOutput(true);
                http.setRequestProperty("Content-Type", "application/json");
                http.setFixedLengthStreamingMode(bytes.length);
                try (OutputStream output = http.getOutputStream()) { output.write(bytes); }
            }
            int status = http.getResponseCode();
            InputStream stream = status == 200 ? http.getInputStream() : http.getErrorStream();
            if (stream == null) throw new IOException("桌面返回错误 " + status);
            JSONObject data;
            try (InputStream input = stream; ByteArrayOutputStream bytes = new ByteArrayOutputStream()) {
                byte[] buffer = new byte[8192];
                int count;
                while ((count = input.read(buffer)) != -1) {
                    if (bytes.size() + count > 2_000_000) throw new IOException("返回内容过长");
                    bytes.write(buffer, 0, count);
                }
                data = new JSONObject(new String(bytes.toByteArray(), StandardCharsets.UTF_8));
            }
            if (status != 200) throw new IOException(data.optString("error", "桌面返回错误 " + status));
            return data;
        } finally {
            http.disconnect();
        }
    }
}
