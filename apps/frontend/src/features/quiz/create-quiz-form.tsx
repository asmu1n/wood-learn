import { Button, Picker, Switch, Text, Textarea, View } from '@tarojs/components';
import Taro from '@tarojs/taro';
import { useRef, useState } from 'react';

import { DocumentLibrary, type SelectedDocument } from '@/features/knowledge/document-library';

import { cn } from '@/lib/cn';

import { createQuizTask } from './api';
import type { Difficulty } from './types';

const counts = ['3', '4', '5', '6', '7', '8', '9', '10'];
const difficulties: { value: Difficulty; label: string }[] = [
    { value: 'mixed', label: '混合' },
    { value: 'easy', label: '简单' },
    { value: 'medium', label: '中等' },
    { value: 'hard', label: '困难' }
];

export function CreateQuizForm() {
    const [topic, setTopic] = useState('');
    const [countIndex, setCount] = useState(0);
    const [difficultyIndex, setDifficulty] = useState(0);
    const [document, setDocument] = useState<SelectedDocument>();
    const [choosingDocument, setChoosingDocument] = useState(false);
    const [generateImages, setGenerateImages] = useState(false);
    const [webSearch, setWebSearch] = useState(false);
    const [links, setLinks] = useState('');
    const [showLinks, setShowLinks] = useState(false);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const [taskId, setTaskId] = useState('');
    const creating = useRef(false);

    async function openQuiz(id: string) {
        await Taro.navigateTo({ url: `/pages/quiz/index?taskId=${encodeURIComponent(id)}` }).catch(() => {
            setError('题目已创建，请点击「查看已创建的任务」继续');
        });
    }

    async function create() {
        const input = topic.trim();
        if (!input || Array.from(input).length > 2000) {
            setError('请输入 1 至 2000 个字符的出题主题');
            return;
        }
        const sourceUrls = [...new Set(links.trim().split(/\s+/).filter(Boolean))];
        if (sourceUrls.length > 3 || sourceUrls.some((url) => !/^https?:\/\/[^/?#]+/i.test(url))) {
            setError('请输入最多 3 条公开的 HTTP(S) 网页链接');
            return;
        }
        if (creating.current) {
            return;
        }

        creating.current = true;
        setBusy(true);
        setError('');
        try {
            const result = await createQuizTask(
                {
                    topic: input,
                    questionCount: Number(counts[countIndex]),
                    difficulty: difficulties[difficultyIndex].value,
                    documentId: document?.id,
                    generateImages: generateImages || undefined,
                    webSearch: webSearch || undefined,
                    sourceUrls: sourceUrls.length ? sourceUrls : undefined
                },
                document?.userId
            );
            setTaskId(result.taskId);
            await openQuiz(result.taskId);
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : '出题请求失败，请重试');
        } finally {
            creating.current = false;
            setBusy(false);
        }
    }

    return (
        <View>
            <View className="mb-2 flex items-center justify-between gap-3">
                <Text className="rounded-xl border border-solid border-line bg-accent-soft px-3 py-2 text-sm font-extrabold text-warm-ink shadow-choice">
                    输入你想学的内容
                </Text>
                <Text
                    aria-hidden
                    className="flex h-11 w-11 items-center justify-center rounded-2xl border border-solid border-line bg-accent-soft text-2xl shadow-paper"
                >
                    🐟
                </Text>
            </View>
            <Textarea
                className="box-border h-24 w-full rounded-2xl border border-solid border-line bg-paper px-4 py-3 text-sm leading-relaxed text-ink shadow-paper"
                placeholder="例如，Go 基础或英语时态"
                value={topic}
                maxlength={4000}
                disabled={busy}
                onInput={(event) => setTopic(event.detail.value)}
            />
            <View className="mt-3 grid grid-cols-2 gap-2">
                <Picker mode="selector" range={counts} value={countIndex} disabled={busy} onChange={(event) => setCount(Number(event.detail.value))}>
                    <View className="m-0 flex min-h-11 items-center justify-between gap-2 rounded-2xl border border-solid border-line bg-paper px-4 py-2 text-center text-sm leading-normal font-extrabold text-muted">
                        <Text>题量 {counts[countIndex]} 题</Text>
                        <Text aria-hidden>⌄</Text>
                    </View>
                </Picker>
                <Picker
                    mode="selector"
                    range={difficulties}
                    rangeKey="label"
                    value={difficultyIndex}
                    disabled={busy}
                    onChange={(event) => setDifficulty(Number(event.detail.value))}
                >
                    <View className="m-0 flex min-h-11 items-center justify-between gap-2 rounded-2xl border border-solid border-line bg-paper px-4 py-2 text-center text-sm leading-normal font-extrabold text-muted">
                        <Text>难度 {difficulties[difficultyIndex].label}</Text>
                        <Text aria-hidden>⌄</Text>
                    </View>
                </Picker>
            </View>
            <View className="mt-3 rounded-2xl border border-solid border-line bg-white px-3 py-2 shadow-paper">
                <View className="flex flex-wrap items-center justify-between gap-2">
                    <Text className="text-sm font-bold">参考文档</Text>
                    <Button
                        className="m-0 flex min-h-8 w-fit max-w-full items-center justify-center gap-2 rounded-full border border-solid border-line bg-accent-soft px-3 py-1 text-center text-xs leading-tight font-extrabold text-accent-ink [&[disabled]]:text-muted! [&[disabled]]:opacity-55"
                        disabled={busy || undefined}
                        onClick={() => setChoosingDocument((open) => !open)}
                    >
                        {choosingDocument ? '关闭选择' : document ? '更换文档' : '选择文档'}
                    </Button>
                </View>
                {document ? <Text className="mt-2 block text-sm break-all text-warm-ink">{document.name}</Text> : null}
                {choosingDocument || document ? (
                    <View className="mt-2 flex flex-wrap gap-2">
                        {document ? (
                            <Button
                                className="m-0 flex min-h-8 w-fit max-w-full items-center justify-center gap-2 rounded-full border border-solid border-line bg-paper px-3 py-1 text-center text-xs leading-tight font-extrabold text-muted [&[disabled]]:text-muted! [&[disabled]]:opacity-55"
                                disabled={busy || undefined}
                                onClick={() => setDocument(undefined)}
                            >
                                移除引用
                            </Button>
                        ) : null}
                        <Button
                            className="m-0 flex min-h-8 w-fit max-w-full items-center justify-center gap-2 rounded-full border border-solid border-line bg-paper px-3 py-1 text-center text-xs leading-tight font-extrabold text-muted [&[disabled]]:text-muted! [&[disabled]]:opacity-55"
                            disabled={busy || undefined}
                            onClick={() => {
                                setChoosingDocument(false);
                                void Taro.navigateTo({ url: '/pages/knowledge/index' });
                            }}
                        >
                            管理知识库
                        </Button>
                    </View>
                ) : null}
                {choosingDocument ? (
                    <DocumentLibrary
                        onChoose={(selected) => {
                            setDocument(selected);
                            setChoosingDocument(false);
                        }}
                    />
                ) : null}
            </View>
            <View className="mt-3 overflow-hidden rounded-2xl border border-solid border-line bg-white shadow-paper">
                <View className={cn('flex min-h-10 items-center justify-between gap-3 px-3 py-1', generateImages && 'bg-accent-soft')}>
                    <Text className="text-sm font-bold">🖼️ 为题目生成配图</Text>
                    <Switch
                        aria-label="为题目生成配图"
                        color="#ff7a2f"
                        checked={generateImages}
                        disabled={busy}
                        onChange={(event) => setGenerateImages(event.detail.value)}
                    />
                </View>
                <View className={cn('border-t border-solid border-line px-3 py-2', webSearch && 'bg-accent-soft')}>
                    <View className="flex min-h-8 items-center justify-between gap-2">
                        <Text className="min-w-0 text-sm font-bold">搜索网络资料</Text>
                        <View className="flex shrink-0 items-center gap-2">
                            <Button
                                className="m-0 flex min-h-8 w-fit max-w-full items-center justify-center gap-2 rounded-full border border-solid border-line bg-paper px-3 py-1 text-center text-xs leading-tight font-extrabold text-muted [&[disabled]]:text-muted! [&[disabled]]:opacity-55"
                                disabled={busy || undefined}
                                onClick={() => setShowLinks((open) => !open)}
                            >
                                {showLinks ? '收起指定网页' : links.trim() ? '编辑指定网页' : '添加指定网页'}
                            </Button>
                            <Switch
                                aria-label="搜索网络资料"
                                color="#ff7a2f"
                                checked={webSearch}
                                disabled={busy}
                                onChange={(event) => setWebSearch(event.detail.value)}
                            />
                        </View>
                    </View>
                    {showLinks ? (
                        <Textarea
                            className="mt-2 box-border h-20 w-full rounded-2xl border border-solid border-line bg-paper px-4 py-3 text-sm leading-relaxed text-ink"
                            placeholder="最多 3 条公开链接，每行一条"
                            value={links}
                            maxlength={4096}
                            disabled={busy}
                            onInput={(event) => setLinks(event.detail.value)}
                        />
                    ) : null}
                </View>
            </View>
            {error ? <Text className="mt-3 block rounded-xl bg-danger-soft px-3 py-2 text-sm text-danger">{error}</Text> : null}
            <Button
                className="mx-auto my-0 mt-4 flex min-h-11 w-full max-w-72 items-center justify-center gap-2 rounded-2xl border border-solid border-transparent bg-accent bg-action-gradient px-4 py-2 text-center text-sm leading-normal font-extrabold text-white shadow-action [&[disabled]]:opacity-55"
                disabled={busy || undefined}
                onClick={() => void create()}
            >
                <Text>{busy ? '正在发起出题' : '开始出题'}</Text>
                {busy ? null : <Text aria-hidden>→</Text>}
            </Button>
            {taskId ? (
                <Button
                    className="mx-auto my-0 mt-3 flex min-h-11 w-full max-w-72 items-center justify-center gap-2 rounded-2xl border border-solid border-line bg-accent-soft px-4 py-2 text-center text-sm leading-normal font-extrabold text-accent-ink [&[disabled]]:text-muted! [&[disabled]]:opacity-55"
                    disabled={busy || undefined}
                    onClick={() => void openQuiz(taskId)}
                >
                    查看已创建的任务
                </Button>
            ) : null}
        </View>
    );
}
