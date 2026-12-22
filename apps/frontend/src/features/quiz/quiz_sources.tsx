import { Button, Text, View } from '@tarojs/components';
import Taro from '@tarojs/taro';

import { cn } from '@/lib/cn';

import type { Quiz } from './types';

export function QuizSources({ quiz, inReview = false }: { quiz: Quiz; inReview?: boolean }) {
    const { knowledgeSource, sources, imageNotices, webNotices } = quiz;
    const notices = [...(imageNotices ?? []), ...(webNotices ?? [])];
    if (!knowledgeSource && !sources?.length && !notices.length) {
        return null;
    }
    return (
        <View
            className={cn('text-sm leading-[var(--leading-data)] wrap-anywhere', inReview ? 'wide:min-w-0 wide:flex-3' : 'mt-8 rule-t-strong py-4')}
        >
            {knowledgeSource ? (
                <View className={cn('rule-t border-rule py-3', inReview && 'wide:border-t-0 wide:pt-0')}>
                    <Text className="block font-mono text-xs leading-[var(--leading-label)] font-normal">
                        参考文档 · 引用 {knowledgeSource.chunkCount} 个片段
                    </Text>
                    <Text className="block font-bold">{knowledgeSource.fileName}</Text>
                </View>
            ) : null}
            {sources?.length ? <Text className="block font-mono text-xs leading-[var(--leading-label)] font-normal">网页来源</Text> : null}
            {sources?.map(({ url, title, kind }) => (
                <View className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-3 rule-t border-rule py-3" key={`${kind}:${url}`}>
                    <View className="min-w-0">
                        {title ? <Text className="block font-bold">{title}</Text> : null}
                        <Text className="block font-mono text-xs leading-[var(--leading-label)] font-normal break-all">{url}</Text>
                    </View>
                    <Button
                        className="sleeve-button rule p-2 hover:bg-spot"
                        aria-label={`复制链接 ${title || url}`}
                        onClick={() => {
                            void Taro.setClipboardData({ data: url }).catch(() => Taro.showToast({ title: '复制失败，请重试', icon: 'none' }));
                        }}
                    >
                        复制链接
                    </Button>
                </View>
            ))}
            {notices.map(({ code, message }, index) => (
                <Text className="block rule-t border-rule py-3" key={`${code}:${index}`}>
                    {message}
                </Text>
            ))}
        </View>
    );
}
