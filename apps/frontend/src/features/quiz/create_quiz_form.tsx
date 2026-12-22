import { Button, Picker, Text, Textarea, View } from '@tarojs/components';
import Taro from '@tarojs/taro';
import { useRef, useState } from 'react';

import { DocumentLibrary, type SelectedDocument } from '@/features/knowledge/document_library';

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
            setShowLinks(true);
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
            <View className="flex items-center justify-between gap-2 rule-t-strong sleeve-caption">
                <Text className="bg-spot px-3 py-1 text-contrast">SIDE A</Text>
                <Text>01 / 闯关出题</Text>
            </View>
            <Text className="mx-0 my-4 block text-2xl leading-[var(--leading-heading)] font-black compact:my-2">今天想闯哪一关？</Text>
            <View className="flex items-center justify-between gap-2">
                <Text className="font-bold">学习主题</Text>
                <Text className="sleeve-data">{Array.from(topic).length} / 2000</Text>
            </View>
            <Textarea
                className="sleeve-field mx-0 my-2 box-border block h-22 w-full rounded-none rule-strong border-rule bg-sleeve-paper p-3 text-base leading-[var(--leading-body)] text-sleeve-ink compact:h-19"
                aria-label="学习主题"
                placeholder="例如，Go 基础或英语时态"
                placeholderClass="text-sleeve-ink opacity-70"
                value={topic}
                maxlength={4000}
                disabled={busy}
                onInput={(event) => setTopic(event.detail.value)}
            />
            <View className="mb-4 grid grid-cols-2 gap-2 compact:mb-2">
                <Picker mode="selector" range={counts} value={countIndex} disabled={busy} onChange={(event) => setCount(Number(event.detail.value))}>
                    <Button className="sleeve-button w-full cursor-pointer home-button rule-strong px-2 font-normal" disabled={busy || undefined}>
                        <Text>题量</Text>
                        <Text className="sleeve-data">{counts[countIndex]} 题 ▾</Text>
                    </Button>
                </Picker>
                <Picker
                    mode="selector"
                    range={difficulties}
                    rangeKey="label"
                    value={difficultyIndex}
                    disabled={busy}
                    onChange={(event) => setDifficulty(Number(event.detail.value))}
                >
                    <Button className="sleeve-button w-full cursor-pointer home-button rule-strong px-2 font-normal" disabled={busy || undefined}>
                        <Text>难度</Text>
                        <Text className="sleeve-data">{difficulties[difficultyIndex].label} ▾</Text>
                    </Button>
                </Picker>
            </View>
            <View className="flex items-center justify-between gap-2 rule-t border-rule text-sm">
                <Text>参考文档</Text>
                <Button className="sleeve-button home-button" disabled={busy || undefined} onClick={() => setChoosingDocument((open) => !open)}>
                    {choosingDocument ? '− 关闭选择' : document ? '更换文档' : '＋ 选择文档'}
                </Button>
            </View>
            {document ? <Text className="block font-bold break-all">{document.name}</Text> : null}
            {choosingDocument || document ? (
                <View className="flex items-center justify-between gap-2">
                    <Button
                        className="sleeve-button home-button"
                        disabled={busy || undefined}
                        onClick={() => {
                            setChoosingDocument(false);
                            void Taro.navigateTo({ url: '/pages/knowledge/index' });
                        }}
                    >
                        管理知识库 ↗
                    </Button>
                    {document ? (
                        <Button className="sleeve-button home-button" disabled={busy || undefined} onClick={() => setDocument(undefined)}>
                            移除引用
                        </Button>
                    ) : null}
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
            <View className="flex items-center justify-between gap-2 rule-t border-rule text-sm">
                <Text>指定网页</Text>
                <Button className="sleeve-button home-button" disabled={busy || undefined} onClick={() => setShowLinks((open) => !open)}>
                    {showLinks ? '− 收起链接' : links.trim() ? '编辑链接' : '＋ 添加链接'}
                </Button>
            </View>
            {showLinks ? (
                <Textarea
                    className="sleeve-field mx-0 my-2 box-border block h-22 w-full rounded-none rule-strong border-rule bg-sleeve-paper p-3 text-base leading-[var(--leading-body)] text-sleeve-ink compact:h-19"
                    aria-label="指定网页"
                    placeholder="最多 3 条公开链接，每行一条"
                    placeholderClass="text-sleeve-ink opacity-70"
                    value={links}
                    maxlength={4096}
                    disabled={busy}
                    onInput={(event) => setLinks(event.detail.value)}
                />
            ) : null}
            <View className="mb-4 flex items-center justify-between gap-2 rule-y border-rule text-sm compact:mb-2">
                {[
                    { label: '搜索网络资料', active: webSearch, toggle: setWebSearch },
                    { label: '生成题目配图', active: generateImages, toggle: setGenerateImages }
                ].map(({ label, active, toggle }) => (
                    <Button
                        key={label}
                        className={cn('sleeve-button flex-1 home-button justify-center', active && 'bg-spot underline')}
                        aria-label={label + (active ? '，已开启' : '，已关闭')}
                        disabled={busy || undefined}
                        onClick={() => toggle(!active)}
                    >
                        <Text className="flex h-4 w-4 items-center justify-center rule-strong" aria-hidden>
                            {active ? '✓' : ''}
                        </Text>
                        {label}
                    </Button>
                ))}
            </View>
            {error ? (
                <Text aria-live="polite" className="mx-0 my-3 block font-bold wrap-anywhere">
                    ! {error}
                </Text>
            ) : null}
            <Button
                className="sleeve-button w-full home-button bg-sleeve-ink px-4 py-3 text-xl text-sleeve-paper"
                disabled={busy || undefined}
                onClick={() => void create()}
            >
                <Text>{busy ? '正在发起出题…' : '开始出题'}</Text>
                {busy ? null : <Text aria-hidden>→</Text>}
            </Button>
            {taskId ? (
                <Button className="sleeve-button home-button" disabled={busy || undefined} onClick={() => void openQuiz(taskId)}>
                    查看已创建的任务 ↗
                </Button>
            ) : null}
        </View>
    );
}
