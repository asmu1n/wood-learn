import { Button, Text, View } from '@tarojs/components';
import Taro from '@tarojs/taro';
import { useEffect, useState } from 'react';

import { type HistoryPage, getHistory } from './api';
import { submissionDate } from './submission_date';

const reportStatus = {
    pending: '等待复盘',
    running: '正在生成复盘',
    completed: '复盘已完成',
    failed: '复盘生成失败'
};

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
        await Taro.navigateTo({ url: `/pages/history_detail/index?submissionId=${encodeURIComponent(submissionId)}` }).catch(() => {
            setNavigationError('无法打开作答详情，请重试');
        });
    }

    function changePage(next: number) {
        setNavigationError('');
        setPage(next);
        void Taro.pageScrollTo({ selector: '#profile-history', duration: 0 });
    }

    return (
        <View id="profile-history">
            <View className="flex flex-wrap items-center justify-between gap-2 rule-b-strong pb-4">
                <Text className="block text-2xl leading-[var(--leading-heading)] font-black">闯关记录</Text>
                {data ? <Text className="sleeve-caption">共 {data.total} 次</Text> : null}
            </View>
            {error ? (
                <View>
                    <Text className="my-4 block text-sm" aria-live="polite">
                        {error}
                    </Text>
                    <Button className="sleeve-button w-full rule-strong" onClick={() => setRetry((value) => value + 1)}>
                        重新加载历史
                    </Button>
                </View>
            ) : data?.items.length ? (
                <>
                    {data.items.map((item, index) => (
                        <Button
                            key={item.submissionId}
                            className="sleeve-button grid w-full grid-cols-[auto_minmax(0,1fr)_1.25rem] items-baseline gap-3 rule-b px-1 py-4 text-left hover:bg-spot wide:gap-4 wide:px-3 narrow:gap-2"
                            onClick={() => void open(item.submissionId)}
                        >
                            <Text className="font-mono text-sm font-bold tracking-[var(--tracking-label)]">
                                {String((page - 1) * data.pageSize + index + 1).padStart(2, '0')}
                            </Text>
                            <View>
                                <Text className="mb-2 block text-base leading-[var(--leading-body)] wide:text-xl">{item.title}</Text>
                                <View className="flex flex-wrap items-center justify-start gap-2 gap-x-3 gap-y-1 font-mono text-xs leading-[var(--leading-label)] font-bold tracking-normal wide:text-sm">
                                    <Text>
                                        答对 {item.correctCount} / {item.questionCount} 题
                                    </Text>
                                    <Text>+{item.experienceGained} XP</Text>
                                </View>
                                <View className="mt-1 flex flex-wrap items-center justify-start gap-2 gap-x-3 gap-y-1 font-mono text-xs leading-[var(--leading-label)] font-normal tracking-normal">
                                    <Text>{submissionDate(item.createdAt)}</Text>
                                    <Text>{reportStatus[item.reportStatus]}</Text>
                                </View>
                            </View>
                            <Text className="text-xl" aria-hidden>
                                ↗
                            </Text>
                        </Button>
                    ))}
                </>
            ) : (
                <View>
                    <Text className="my-4 block text-sm" aria-live="polite">
                        {data ? (page === 1 ? '还没有闯关记录' : '本页暂无记录') : '正在加载闯关记录…'}
                    </Text>
                    {data && page === 1 ? (
                        <Button
                            className="sleeve-button w-full rule-strong bg-sleeve-ink text-sleeve-paper"
                            onClick={() => Taro.switchTab({ url: '/pages/index/index' })}
                        >
                            去闯关 →
                        </Button>
                    ) : null}
                </View>
            )}
            {data && (pages > 1 || page > 1) ? (
                <View className="mt-4 flex flex-wrap items-center justify-between gap-2">
                    <Button className="sleeve-button rule-strong" disabled={page <= 1 || undefined} onClick={() => changePage(page - 1)}>
                        ← 上一页
                    </Button>
                    <Text className="sleeve-caption">
                        {page} / {pages}
                    </Text>
                    <Button className="sleeve-button rule-strong" disabled={page >= pages || undefined} onClick={() => changePage(page + 1)}>
                        下一页 →
                    </Button>
                </View>
            ) : null}
            {navigationError ? (
                <Text className="my-4 block text-sm" aria-live="polite">
                    {navigationError}
                </Text>
            ) : null}
        </View>
    );
}
