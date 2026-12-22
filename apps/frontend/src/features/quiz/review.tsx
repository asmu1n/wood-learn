import { Button, Text, View } from '@tarojs/components';
import { useState } from 'react';

import { cn } from '@/lib/cn';

import { optionLabels } from './option_labels';
import { QuestionImage } from './question_image';
import type { Question, Report } from './types';

function duration(ms: number) {
    return ms < 1000 ? `${ms} 毫秒` : `${(Math.round(ms / 100) / 10).toFixed(1)} 秒`;
}

export function ScoreSummary({ report, title, averageDurationMs }: { report: Report; title?: string; averageDurationMs?: number }) {
    const accuracy = report.questionCount ? Math.round((100 * report.correctCount) / report.questionCount) : 0;
    return (
        <View>
            <Text className="block text-xl leading-[var(--leading-subheading)] font-black wide:text-2xl wide:leading-[var(--leading-heading)]">
                {title || '闯关复盘'}
            </Text>
            <View className="my-4 flex items-center justify-between gap-2">
                <View>
                    <Text className="sleeve-caption">正确率</Text>
                    <Text className="block text-6xl leading-[var(--leading-display)] font-black tracking-[var(--tracking-display)] poster:text-8xl">
                        {accuracy}%
                    </Text>
                </View>
                <View
                    className="mr-1 flex aspect-square w-24 items-center justify-center rounded-full bg-sleeve-ink disc-rim poster:w-30"
                    aria-hidden
                >
                    <View className="flex aspect-square w-[48%] items-center justify-center rounded-full bg-spot">
                        <View className="flex aspect-square w-[16%] items-center justify-center rounded-full bg-sleeve-paper" />
                    </View>
                </View>
            </View>
            <View className="flex flex-wrap items-center justify-between gap-2 rule-y py-2 sleeve-data">
                <Text>
                    答对 {report.correctCount} / {report.questionCount} 题
                </Text>
                <Text>答错 {report.questionCount - report.correctCount} 题</Text>
                <Text className="bg-sleeve-ink px-2 py-1 text-sleeve-paper">+{report.experienceGained} XP</Text>
            </View>
            {averageDurationMs !== undefined ? <Text className="mt-2 block sleeve-data">平均每题 {duration(averageDurationMs)}</Text> : null}
        </View>
    );
}

export function ResultList({ report, questions, userId }: { report: Report; questions?: Question[]; userId?: string }) {
    const { results } = report;
    const firstMiss = results.find((result) => !result.correct);
    const [mistakesOnly, setMistakesOnly] = useState(false);
    const [openId, setOpenId] = useState<string | undefined>(() => (firstMiss ?? results[0])?.questionId);
    const byId = new Map(questions?.map((question) => [question.id, question]));
    const filtered = mistakesOnly && !!firstMiss;
    return (
        <View className="self-start rule-b wide:col-start-2 wide:row-[1/3]">
            <View className="mb-3 flex min-h-11 flex-wrap items-center justify-between gap-2">
                <Text className="block text-xl leading-[var(--leading-subheading)] font-black">逐题解析</Text>
                {firstMiss ? (
                    <View className="flex rule-strong">
                        {[false, true].map((only) => (
                            <Button
                                key={String(only)}
                                aria-pressed={filtered === only}
                                className={cn('sleeve-button', only && 'rule-l-strong', filtered === only && 'bg-spot text-contrast underline')}
                                onClick={() => {
                                    setMistakesOnly(only);
                                    if (only && !results.some((result) => result.questionId === openId && !result.correct)) {
                                        setOpenId(firstMiss.questionId);
                                    }
                                }}
                            >
                                {only ? '只看错题' : '全部'}
                            </Button>
                        ))}
                    </View>
                ) : (
                    <Text className="sleeve-caption">{results.length ? '✓ 全部答对' : ''}</Text>
                )}
            </View>
            {results.map((result, index) => {
                if (filtered && result.correct) return null;
                const question = byId.get(result.questionId);
                const open = openId === result.questionId;
                return (
                    <View className="rule-t" key={result.questionId}>
                        <Button
                            className={cn(
                                'sleeve-button grid w-full grid-cols-[1.5rem_minmax(0,1fr)_auto_1rem] px-2 py-4 text-left text-base wide:px-4',
                                open && 'bg-spot text-contrast'
                            )}
                            aria-expanded={open}
                            onClick={() => setOpenId(open ? undefined : result.questionId)}
                        >
                            <Text className={cn('sleeve-data', open && 'underline underline-offset-4')}>{String(index + 1).padStart(2, '0')}</Text>
                            <Text className="whitespace-pre-wrap">{question?.stem || `第 ${index + 1} 题`}</Text>
                            <Text className="sleeve-caption whitespace-nowrap">{result.correct ? '✓ 正确' : '× 错误'}</Text>
                            <Text aria-hidden>{open ? '−' : '＋'}</Text>
                        </Button>
                        {open ? (
                            <View className="px-2 pt-2 pb-4 wide:px-8">
                                {question?.imageUrl && userId ? (
                                    <QuestionImage key={question.imageUrl} userId={userId} url={question.imageUrl} />
                                ) : null}
                                <View className="mt-2 grid grid-cols-[4.25rem_minmax(0,1fr)] gap-2 text-sm">
                                    <Text>你的选择</Text>
                                    <Text>{optionLabels(result.selectedOptionIds, question) || '未作答'}</Text>
                                </View>
                                <View className="mt-2 grid grid-cols-[4.25rem_minmax(0,1fr)] gap-2 text-sm">
                                    <Text>正确答案</Text>
                                    <Text className="font-bold">{optionLabels(result.correctOptionIds, question)}</Text>
                                </View>
                                {result.explanation ? <Text className="my-3 block whitespace-pre-wrap">{result.explanation}</Text> : null}
                                {result.durationMs !== undefined ? (
                                    <Text className="mt-2 block sleeve-caption">用时 {duration(result.durationMs)}</Text>
                                ) : null}
                            </View>
                        ) : null}
                    </View>
                );
            })}
            {!results.length ? <Text className="my-3 block whitespace-pre-wrap">暂无逐题结果</Text> : null}
        </View>
    );
}

export function StudyNotes({ report, error, retry }: { report: Report; error?: string; retry: () => void }) {
    const feedback = report.feedback;
    const status = report.status === 'failed' ? report.error || '复盘生成失败' : report.status === 'completed' ? '暂无复盘建议' : '正在生成学习建议…';
    return (
        <View className="rule-t-strong pt-4">
            <Text className="block text-xl leading-[var(--leading-subheading)] font-black">学习建议</Text>
            <View aria-live="polite">
                {feedback ? (
                    <>
                        <Text className="my-3 block whitespace-pre-wrap">{feedback.summary}</Text>
                        {feedback.recommendations.map((item, i) => (
                            <View className="flex items-baseline justify-start gap-2 rule-t py-3" key={i}>
                                <Text className="min-w-6 shrink-0 sleeve-data">{String(i + 1).padStart(2, '0')}</Text>
                                <Text>{item}</Text>
                            </View>
                        ))}
                    </>
                ) : (
                    <Text className="my-3 block whitespace-pre-wrap">{error || status}</Text>
                )}
            </View>
            {error ? (
                <Button className="sleeve-button sleeve-action" onClick={retry}>
                    继续查询
                </Button>
            ) : null}
        </View>
    );
}
