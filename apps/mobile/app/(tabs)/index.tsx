import { useMemo, useState } from 'react';
import {
  ActivityIndicator,
  Pressable,
  ScrollView,
  StyleSheet,
  TextInput,
  View,
} from 'react-native';

import type { CreateDesign } from '@/../src/api/generated/models/CreateDesign';
import { createApiClient } from '@/src/api/client';
import { useAppAuth } from '@/src/features/auth/provider';
import { saveDesign } from '@/src/features/design/service';
import { ThemedText } from '@/components/ThemedText';
import { ThemedView } from '@/components/ThemedView';

const apiBaseUrl = process.env.EXPO_PUBLIC_API_BASE_URL ?? '';
const initialStoneId = process.env.EXPO_PUBLIC_DEMO_STONE_ID ?? '';

function PrimaryButton({
  label,
  onPress,
  disabled = false,
}: {
  label: string;
  onPress: () => void;
  disabled?: boolean;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled }}
      disabled={disabled}
      onPress={onPress}
      style={({ pressed }) => [
        styles.primaryButton,
        disabled && styles.disabledButton,
        pressed && !disabled && styles.pressedButton,
      ]}>
      <ThemedText style={styles.primaryButtonLabel}>{label}</ThemedText>
    </Pressable>
  );
}

function SignInPanel() {
  const auth = useAppAuth();

  return (
    <ThemedView style={styles.centered}>
      <ThemedText type="title">AURA</ThemedText>
      <ThemedText type="subtitle" style={styles.panelTitle}>
        登录后保存你的设计
      </ThemedText>
      <ThemedText style={styles.muted}>
        当前登录由 Clerk 管理。真实 provider 是否可用，以 Clerk 返回结果为准。
      </ThemedText>
      <View style={styles.buttonGroup}>
        <PrimaryButton
          label="使用 Google 登录"
          onPress={() => void auth.signInWithProvider('oauth_google')}
        />
        <PrimaryButton
          label="使用 Apple 登录"
          onPress={() => void auth.signInWithProvider('oauth_apple')}
        />
      </View>
      {auth.error ? <ThemedText style={styles.error}>{auth.error}</ThemedText> : null}
    </ThemedView>
  );
}

function ConfigurationPanel() {
  return (
    <ThemedView style={styles.centered}>
      <ThemedText type="title">AURA</ThemedText>
      <ThemedText type="subtitle" style={styles.panelTitle}>
        移动端环境尚未配置
      </ThemedText>
      <ThemedText style={styles.muted}>
        需要 EXPO_PUBLIC_CLERK_PUBLISHABLE_KEY 和 EXPO_PUBLIC_API_BASE_URL 后才能登录并保存设计。
      </ThemedText>
    </ThemedView>
  );
}

function DesignEditor() {
  const auth = useAppAuth();
  const [stoneId, setStoneId] = useState(initialStoneId);
  const [beadSize, setBeadSize] = useState('8');
  const [wrist, setWrist] = useState('16');
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const api = useMemo(
    () =>
      apiBaseUrl
        ? createApiClient({ baseUrl: apiBaseUrl, getToken: auth.getToken })
        : null,
    [auth.getToken],
  );

  const onSave = async () => {
    setMessage(null);
    setError(null);
    if (!api) {
      setError('API 地址未配置，未发起保存请求');
      return;
    }
    if (!stoneId.trim()) {
      setError('请输入已上架商品的 stone UUID');
      return;
    }

    const input: CreateDesign = {
      beadSizeMm: Number(beadSize),
      wristCm: Number(wrist),
      items: [{ stoneId: stoneId.trim(), position: 1, beadCount: 20 }],
    };

    setSaving(true);
    try {
      const saved = await saveDesign(api, auth.getToken, input);
      setMessage(`设计已保存：${saved.id}`);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : '设计保存失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <ScrollView contentContainerStyle={styles.content}>
      <ThemedText type="title">设计工作台</ThemedText>
      <ThemedText style={styles.muted}>
        保存会调用真实 API；没有有效 Clerk 会话、API 地址或商品 UUID 时不会伪造成功。
      </ThemedText>

      <ThemedView style={styles.form}>
        <ThemedText type="subtitle">设计参数</ThemedText>
        <ThemedText style={styles.label}>Stone UUID</ThemedText>
        <TextInput
          autoCapitalize="none"
          autoCorrect={false}
          onChangeText={setStoneId}
          placeholder="0198f2a0-..."
          placeholderTextColor="#82909a"
          style={styles.input}
          value={stoneId}
        />
        <ThemedText style={styles.label}>珠径（毫米）</ThemedText>
        <TextInput
          keyboardType="decimal-pad"
          onChangeText={setBeadSize}
          style={styles.input}
          value={beadSize}
        />
        <ThemedText style={styles.label}>手腕（厘米）</ThemedText>
        <TextInput
          keyboardType="decimal-pad"
          onChangeText={setWrist}
          style={styles.input}
          value={wrist}
        />
        <PrimaryButton label={saving ? '保存中...' : '保存设计'} onPress={() => void onSave()} disabled={saving} />
        {saving ? <ActivityIndicator color="#0a7ea4" style={styles.loader} /> : null}
        {message ? <ThemedText style={styles.success}>{message}</ThemedText> : null}
        {error ? <ThemedText style={styles.error}>{error}</ThemedText> : null}
      </ThemedView>

      <Pressable accessibilityRole="button" onPress={() => void auth.signOut()} style={styles.secondaryButton}>
        <ThemedText style={styles.secondaryButtonLabel}>退出登录</ThemedText>
      </Pressable>
    </ScrollView>
  );
}

export default function HomeScreen() {
  const auth = useAppAuth();

  if (!auth.isConfigured) {
    return <ConfigurationPanel />;
  }
  if (!auth.isLoaded) {
    return (
      <ThemedView style={styles.centered}>
        <ActivityIndicator color="#0a7ea4" />
        <ThemedText style={styles.muted}>正在读取登录状态</ThemedText>
      </ThemedView>
    );
  }
  if (!auth.isSignedIn) {
    return <SignInPanel />;
  }
  return <DesignEditor />;
}

const styles = StyleSheet.create({
  centered: {
    flex: 1,
    justifyContent: 'center',
    padding: 24,
    gap: 12,
  },
  content: {
    padding: 24,
    gap: 16,
  },
  panelTitle: {
    marginTop: 8,
  },
  muted: {
    color: '#5e6b73',
    lineHeight: 22,
  },
  buttonGroup: {
    gap: 12,
    marginTop: 16,
  },
  primaryButton: {
    alignItems: 'center',
    backgroundColor: '#0a7ea4',
    borderRadius: 8,
    minHeight: 48,
    justifyContent: 'center',
    paddingHorizontal: 16,
  },
  disabledButton: {
    opacity: 0.6,
  },
  pressedButton: {
    opacity: 0.8,
  },
  primaryButtonLabel: {
    color: '#ffffff',
    fontWeight: '700',
  },
  form: {
    gap: 10,
    padding: 18,
    borderRadius: 8,
    backgroundColor: '#f2f7f9',
  },
  label: {
    fontWeight: '600',
    marginTop: 4,
  },
  input: {
    backgroundColor: '#ffffff',
    borderColor: '#c8d5da',
    borderRadius: 6,
    borderWidth: 1,
    color: '#11181c',
    minHeight: 46,
    paddingHorizontal: 12,
  },
  loader: {
    marginTop: 2,
  },
  success: {
    color: '#16794c',
  },
  error: {
    color: '#b42318',
  },
  secondaryButton: {
    alignItems: 'center',
    minHeight: 44,
    justifyContent: 'center',
  },
  secondaryButtonLabel: {
    color: '#0a7ea4',
    fontWeight: '600',
  },
});
