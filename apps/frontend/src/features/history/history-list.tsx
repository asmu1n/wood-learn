import { Button, Text, View } from '@tarojs/components';
import Taro from '@tarojs/taro';
import { useEffect, useState } from 'react';

import { type HistoryPage, getHistory } from './api';

const reportStatus = {
    pending: '等待复盘',
    running: '正在生成复盘',
    completed: '复盘已完成',
    failed: '复盘生成失败'
};

function submissionDate(value: string) {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) {
        return '';
    }
    const day = [date.getFullYear(), date.getMonth() + 1, date.getDate()].map((part) => String(part).padStart(2, '0')).join('-');
    const time = [date.getHours(), date.getMinutes()].map((part) => String(part).padStart(2, '0')).join(':');
    return `${day} ${time}`;
}

export function HistoryList({ userId, revision }: { userId: string; revision: number }) {
    const [page, setPage] = useState(1);
    const [retry, setRetry] = useState(0);
    const [result, setResult] = useState<
        { page: number; retry: number; revision: number } & ({ data: HistoryPage; error?: never } | { error: string; data?: never })
    >();
    const [navigationError, setNavigationError] = useState('');

    useEffect(() => {
        let active = true;
        getHistory(userId, page).then(
            (data) => {
                if (active) {
                    setResult({ data, page, retry, revision });
                }
            },
            (cause: unknown) => {
                if (active) {
                    setResult({ error: cause instanceof Error ? cause.message : '历史记录加载失败', page, retry, revision });
                }
            }
        );
        return () => {
            active = false;
        };
    }, [userId, page, retry, revision]);

    const current = result?.page === page && result.retry === retry && result.revision === revision ? result : undefined;
    const { data, error } = current ?? {};
    const pages = data ? Math.max(1, Math.ceil(data.total / data.pageSize)) : 1;

    async function open(submissionId: string) {
        setNavigationError('');
        await Taro.navigateTo({ url: `/pages/history-detail/index?submissionId=${encodeURIComponent(submissionId)}` }).catch(() => {
            setNavigationError('无法打开作答详情，请重试');
        });
    }

    return (
        <View className="mt-5">
            <Text className="mb-3 block text-lg font-extrabold">闯关记录</Text>
            {error ? (
                <View className="study-panel">
                    <Text className="block text-sm text-danger">{error}</Text>
                    <Button className="study-button study-button-secondary mt-3" onClick={() => setRetry((value) => value + 1)}>
                        重新加载历史
                    </Button>
                </View>
            ) : data?.items.length ? (
                <View className="divide-y divide-solid divide-line overflow-hidden rounded-2xl border border-solid border-line bg-white shadow-paper">
                    {data.items.map((item) => (
                        <Button
                            key={item.submissionId}
                            className="m-0 flex w-full items-center justify-between gap-2 rounded-none bg-white px-4 py-3 text-left leading-normal"
                            onClick={() => void open(item.submissionId)}
                        >
                            <View className="min-w-0 flex-1">
                                <Text className="block text-sm font-bold break-words text-ink">{item.title}</Text>
                                <Text className="mt-1 block text-xs text-warm-ink">
                                    答对 {item.correctCount} / {item.questionCount} 题 · +{item.experienceGained} XP
                                </Text>
                                <Text className="mt-1 block text-xs text-muted">
                                    {submissionDate(item.createdAt)} · {reportStatus[item.reportStatus]}
                                </Text>
                            </View>
                            <Text aria-hidden className="shrink-0 text-lg text-accent-ink">
                                ›
                            </Text>
                        </Button>
                    ))}
                    {pages > 1 ? (
                        <View className="flex items-center justify-between gap-2 px-3 py-2">
                            <Button
                                className="study-button study-button-muted study-button-small"
                                disabled={page <= 1 || undefined}
                                onClick={() => setPage(page - 1)}
                            >
                                上一页
                            </Button>
                            <Text className="text-xs text-muted">
                                第 {page} / {pages} 页
                            </Text>
                            <Button
                                className="study-button study-button-muted study-button-small"
                                disabled={page >= pages}
                                onClick={() => setPage(page + 1)}
                            >
                                下一页
                            </Button>
                        </View>
                    ) : null}
                </View>
            ) : (
                <View className="study-panel text-center">
                    <Text className="text-sm text-muted">{data ? '暂无作答记录' : '正在加载学习历史'}</Text>
                </View>
            )}
            {navigationError ? <Text className="mt-3 block text-sm text-danger">{navigationError}</Text> : null}
        </View>
    );
}
