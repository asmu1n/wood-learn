import { Button, Text, View } from '@tarojs/components';
import Taro, { useDidHide, useDidShow } from '@tarojs/taro';
import { useEffect, useRef, useState } from 'react';

import { cn } from '@/lib/cn';

import { submitQuiz } from './api';
import { clearAttempt, newAttemptKey, readAttempt, saveAttempt } from './attempt';
import { QuestionImage } from './question_image';
import { QuizSources } from './quiz_sources';
import type { Answer, FrozenAttempt, Quiz } from './types';

const questionLabels = { single: '单选题', multiple: '多选题', judge: '判断题' };

export function QuizAttempt({ quiz, userId }: { quiz: Quiz; userId: string }) {
    const [index, setIndex] = useState(0);
    const [selections, setSelections] = useState<Record<string, string[]>>({});
    const [frozen, setFrozen] = useState(() => readAttempt(userId, quiz.quizId));
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const inFlight = useRef(false);
    const visible = useRef(true);
    const durations = useRef<Record<string, number>>({});
    const enteredAt = useRef<number | undefined>(undefined);
    const question = quiz.questions[index];
    const selected = selections[question.id] ?? [];
    const answeredCount = quiz.questions.filter(({ id }) => selections[id]?.length).length;

    const firstMissing = quiz.questions.findIndex(({ id }) => !selections[id]?.length);
    const last = index === quiz.questions.length - 1;

    function stopClock() {
        if (enteredAt.current !== undefined) {
            durations.current[question.id] = (durations.current[question.id] ?? 0) + Math.max(0, Date.now() - enteredAt.current);
            enteredAt.current = undefined;
        }
    }

    useEffect(() => {
        visible.current = true;
        if (enteredAt.current === undefined) {
            enteredAt.current = Date.now();
        }
        return () => {
            visible.current = false;
        };
    }, []);
    useDidShow(() => {
        visible.current = true;
        if (!frozen && enteredAt.current === undefined) {
            enteredAt.current = Date.now();
        }
    });
    useDidHide(() => {
        visible.current = false;
        stopClock();
    });

    function choose(optionId: string) {
        if (inFlight.current || frozen) {
            return;
        }
        setSelections((previous) => {
            const value = previous[question.id] ?? [];
            const next =
                question.type === 'multiple' ? (value.includes(optionId) ? value.filter((id) => id !== optionId) : [...value, optionId]) : [optionId];
            return { ...previous, [question.id]: next };
        });
    }

    function move(next: number) {
        if (next === index || next < 0 || next >= quiz.questions.length || frozen || inFlight.current) return;
        stopClock();
        enteredAt.current = Date.now();
        setIndex(next);
        void Taro.pageScrollTo({ scrollTop: 0, duration: 0 });
    }

    async function openReport(submissionId: string) {
        await Taro.redirectTo({ url: `/pages/report/index?submissionId=${encodeURIComponent(submissionId)}` });
    }

    async function submit() {
        if (inFlight.current || (!frozen && answeredCount !== quiz.questions.length)) {
            return;
        }

        inFlight.current = true;
        setBusy(true);
        setError('');
        stopClock();

        try {
            let attempt: FrozenAttempt | undefined = frozen;
            if (!attempt) {
                const answers: Answer[] = quiz.questions.map(({ id }) => ({
                    questionId: id,
                    selectedOptionIds: [...selections[id]],
                    durationMs: durations.current[id] ?? 0
                }));
                attempt = { key: await newAttemptKey(), answers };
                saveAttempt(userId, quiz.quizId, attempt);
                setFrozen(attempt);
            }
            let submissionId = attempt.submissionId;
            if (!submissionId) {
                const score = await submitQuiz(quiz.quizId, userId, attempt);
                submissionId = score.submissionId;
                attempt = { ...attempt, submissionId };
                setFrozen(attempt);
                try {
                    saveAttempt(userId, quiz.quizId, attempt);
                } catch {
                    // 交卷前保存的原始提交仍可安全重放。
                }
            }
            if (visible.current) {
                await openReport(submissionId);
            }
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : '交卷失败，请重试');
        } finally {
            inFlight.current = false;
            setBusy(false);
        }
    }

    function restart() {
        try {
            clearAttempt(userId, quiz.quizId);
            durations.current = {};
            enteredAt.current = Date.now();
            setFrozen(undefined);
            setSelections({});
            setIndex(0);
            setError('');
        } catch {
            setError('无法清理本地作答，请重试');
        }
    }

    return (
        <View className="mt-4 grid grid-cols-1 gap-6 wide:mt-12 wide:grid-cols-[minmax(16rem,1fr)_minmax(0,2fr)] wide:gap-12">
            <View>
                <View className="mb-4 flex items-center justify-start gap-4 wide:mb-8 wide:flex-col wide:items-start">
                    <View
                        className="flex aspect-square w-16 shrink-0 items-center justify-center rounded-full bg-sleeve-ink wide:w-36 wide:disc-rim"
                        aria-hidden
                    >
                        <Text className="flex aspect-square w-[58%] items-center justify-center rounded-full bg-spot font-mono text-xl leading-none font-black text-contrast wide:text-2xl">
                            {frozen ? 'B' : String(index + 1).padStart(2, '0')}
                        </Text>
                    </View>
                    <View className="min-w-0">
                        <Text className="block text-xl leading-[var(--leading-subheading)] font-black wide:text-2xl">{quiz.title}</Text>
                        {quiz.summary ? <Text className="mt-1 block text-sm wide:mt-3 wide:text-base">{quiz.summary}</Text> : null}
                    </View>
                </View>
                {!frozen ? (
                    <>
                        <View className="mb-2 flex items-center justify-between gap-2 sleeve-data">
                            <Text>答题卡</Text>
                            <Text>
                                已答 {answeredCount} / {quiz.questions.length} 题
                            </Text>
                        </View>
                        <View className="grid grid-cols-5 gap-1">
                            {quiz.questions.map(({ id }, i) => {
                                const done = Boolean(selections[id]?.length);
                                return (
                                    <Button
                                        key={id}
                                        className={cn('sleeve-button quiz-button rule p-0 sleeve-data', i === index && 'bg-spot underline')}
                                        aria-label={`第 ${i + 1} 题，${done ? '已答' : '未答'}`}
                                        aria-pressed={i === index}
                                        onClick={() => move(i)}
                                    >
                                        {String(i + 1).padStart(2, '0')}
                                        {done ? ' ✓' : ''}
                                    </Button>
                                );
                            })}
                        </View>
                    </>
                ) : null}
            </View>
            <View>
                {frozen ? (
                    <Text className="block text-xl leading-[var(--leading-subheading)] font-black wide:text-2xl" aria-live="polite">
                        {frozen.submissionId ? '已交卷' : '作答已保存，等待确认交卷结果'}
                    </Text>
                ) : (
                    <>
                        <View className="flex items-center justify-between gap-2 rule-t-strong sleeve-data">
                            <Text className="bg-sleeve-ink px-3 py-1 text-sleeve-paper">{questionLabels[question.type]}</Text>
                            <Text>
                                第 {index + 1} / {quiz.questions.length} 题
                            </Text>
                        </View>
                        <Text className="mt-4 block text-xl leading-[1.4] font-black whitespace-pre-wrap wide:text-2xl" aria-live="polite">
                            {question.stem}
                        </Text>
                        {question.imageUrl ? <QuestionImage key={question.imageUrl} url={question.imageUrl} userId={userId} /> : null}
                        <View className="mx-0 mt-6 mb-3 rule-b">
                            {question.options.map((option) => {
                                const checked = selected.includes(option.id);
                                return (
                                    <Button
                                        key={option.id}
                                        className={cn(
                                            'sleeve-button grid quiz-button grid-cols-[2rem_minmax(0,1fr)_1.25rem] rule-t px-3 py-4 text-left',
                                            checked ? 'bg-spot font-bold' : 'font-normal'
                                        )}
                                        aria-pressed={checked}
                                        onClick={() => choose(option.id)}
                                    >
                                        <Text className={cn('sleeve-data', checked && 'underline underline-offset-4')}>{option.id}</Text>
                                        <Text className="whitespace-pre-wrap">{option.text}</Text>
                                        <Text aria-hidden>{checked ? '✓' : ''}</Text>
                                    </Button>
                                );
                            })}
                        </View>
                        <View className="flex items-center justify-between gap-2 sleeve-caption" aria-live="polite">
                            <Text>
                                {selected.length
                                    ? `已选 ${selected.join('、')}`
                                    : question.type === 'multiple'
                                      ? '可选多项，再点一次取消'
                                      : '请选择一项'}
                            </Text>
                            {firstMissing === -1 ? <Text>已全部作答</Text> : null}
                        </View>
                        <View className="mt-4 flex items-center justify-between gap-2">
                            <Button
                                className="sleeve-button quiz-button rule-strong"
                                disabled={index === 0 || undefined}
                                onClick={() => move(index - 1)}
                            >
                                ← 上一题
                            </Button>
                            {!last ? (
                                <Button
                                    className={cn('sleeve-button quiz-button rule-strong', firstMissing !== -1 && 'bg-sleeve-ink text-sleeve-paper')}
                                    onClick={() => move(index + 1)}
                                >
                                    下一题 →
                                </Button>
                            ) : firstMissing !== -1 && firstMissing !== index ? (
                                <Button
                                    className="sleeve-button quiz-button rule-strong bg-sleeve-ink text-sleeve-paper"
                                    onClick={() => move(firstMissing)}
                                >
                                    去答第 {firstMissing + 1} 题 →
                                </Button>
                            ) : null}
                        </View>
                    </>
                )}
                {error ? (
                    <Text className="mt-3 block font-bold" aria-live="polite">
                        ! {error}
                    </Text>
                ) : null}
                {frozen || firstMissing === -1 || last ? (
                    <Button
                        className="sleeve-button mt-3 block quiz-button rule-strong bg-sleeve-ink text-sleeve-paper"
                        disabled={busy || (!frozen && firstMissing !== -1) || undefined}
                        onClick={() => void submit()}
                    >
                        {busy
                            ? '正在交卷…'
                            : frozen?.submissionId
                              ? '查看复盘 →'
                              : frozen
                                ? '重试交卷'
                                : firstMissing !== -1
                                  ? `还有 ${quiz.questions.length - answeredCount} 题未答`
                                  : '交卷 →'}
                    </Button>
                ) : null}
                {frozen?.submissionId ? (
                    <Button className="sleeve-button mt-3 block quiz-button rule-strong" disabled={busy || undefined} onClick={restart}>
                        再答一次
                    </Button>
                ) : null}
                <QuizSources quiz={quiz} />
            </View>
        </View>
    );
}
