import { StyleSheet } from 'react-native';

import { ThemedText } from '@/components/ThemedText';
import { ThemedView } from '@/components/ThemedView';

export default function ExploreScreen() {
  return (
    <ThemedView style={styles.container}>
      <ThemedText type="title">AURA</ThemedText>
      <ThemedText type="subtitle">从设计开始</ThemedText>
      <ThemedText style={styles.body}>
        先选择可用商品并保存设计。报价、购物袋和支付会沿用服务端快照，真实支付 provider
        尚未接入时不会生成支付成功状态。
      </ThemedText>
    </ThemedView>
  );
}

const styles = StyleSheet.create({
  container: {
    flex: 1,
    gap: 16,
    padding: 24,
    paddingTop: 72,
  },
  body: {
    color: '#5e6b73',
    lineHeight: 24,
  },
});
