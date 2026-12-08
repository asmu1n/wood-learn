import { Button, Text, View } from '@tarojs/components';
import Taro from '@tarojs/taro';

import type { Quiz } from './types';

export function QuizSources({ quiz }: { quiz: Quiz }) {
    const { knowledgeSource, sources, imageNotices, webNotices } = quiz;
    const notices = [...(imageNotices ?? []), ...(webNotices ?? [])];
    if (!knowledgeSource && !sources?.length && !notices.length) {
        return null;
    }
    return (
        <View className="mb-4 rounded-2xl border border-solid border-line bg-white px-4 py-4 shadow-paper">
            {knowledgeSource ? (
                <Text className="block text-sm break-all">
                    参考文档 · {knowledgeSource.fileName} · 引用 {knowledgeSource.chunkCount} 个片段
                </Text>
            ) : null}
            {sources?.length ? <Text className="mt-2 block text-sm font-semibold">网页来源</Text> : null}
            {sources?.map(({ url, title, kind }) => (
                <View className="mt-2 rounded-xl border border-solid border-line bg-paper p-3" key={`${kind}:${url}`}>
                    <Text className="block text-sm break-all">{title || url}</Text>
                    {title ? <Text className="block text-xs break-all text-muted">{url}</Text> : null}
                    <Button
                        className="m-0 mt-2 flex min-h-8 w-fit max-w-full items-center justify-center gap-2 rounded-full border border-solid border-line bg-accent-soft px-3 py-1 text-center text-xs leading-tight font-extrabold text-accent-ink"
                        onClick={() => {
                            void Taro.setClipboardData({ data: url }).catch(() => Taro.showToast({ title: '复制失败，请重试', icon: 'none' }));
                        }}
                    >
                        复制链接
                    </Button>
                </View>
            ))}
            {notices.map(({ code, message }) => (
                <Text className="mt-2 block rounded-lg bg-accent-soft px-3 py-2 text-sm text-accent-ink" key={code}>
                    {message}
                </Text>
            ))}
        </View>
    );
}
