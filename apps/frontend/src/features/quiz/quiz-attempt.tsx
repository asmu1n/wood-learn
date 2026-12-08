import { Button, Text, View } from '@tarojs/components';
import Taro, { useDidHide, useDidShow } from '@tarojs/taro';
import { useEffect, useRef, useState } from 'react';

import { cn } from '@/lib/cn';

import { submitQuiz } from './api';
import { clearAttempt, newAttemptKey, readAttempt, saveAttempt } from './attempt';
import { QuestionImage } from './question-image';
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
        stopClock();
        enteredAt.current = Date.now();
        setIndex(next);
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
        <View>
            {frozen ? (
                <Text className="block rounded-2xl border border-solid border-line bg-white px-4 py-4 font-bold shadow-paper">
                    {frozen.submissionId ? '已交卷' : '作答已保存，等待确认交卷结果'}
                </Text>
            ) : (
                <>
                    <View className="flex items-center justify-between gap-2">
                        <Text className="text-sm font-bold text-muted">
                            第 {index + 1} / {quiz.questions.length} 题
                        </Text>
                        <Text className="rounded-full bg-accent-soft px-3 py-1 text-xs font-bold text-accent-ink">
                            {questionLabels[question.type]}
                        </Text>
                    </View>
                    <View className="mt-2 h-2 overflow-hidden rounded-full bg-line" aria-hidden>
                        <View
                            className="h-full rounded-full bg-progress-gradient"
                            style={{ width: `${((index + 1) / quiz.questions.length) * 100}%` }}
                        />
                    </View>
                    <Text className="mt-2 block text-xs text-muted">
                        已答 {answeredCount} / {quiz.questions.length} 题
                    </Text>
                    <Text className="mt-4 block text-2xl leading-snug font-extrabold break-words">{question.stem}</Text>
                    {question.imageUrl ? <QuestionImage key={question.imageUrl} url={question.imageUrl} userId={userId} /> : null}
                    <View className="mt-4 flex flex-col gap-3">
                        {question.options.map((option) => {
                            const checked = selected.includes(option.id);
                            return (
                                <Button
                                    key={option.id}
                                    className={cn(
                                        'm-0 min-h-12 w-full rounded-2xl border border-solid px-4 py-3 text-left text-base leading-snug font-bold wrap-break-word shadow-choice',
                                        checked ? 'border-accent bg-accent-soft text-accent-ink' : 'border-line bg-paper text-ink'
                                    )}
                                    aria-pressed={checked}
                                    onClick={() => choose(option.id)}
                                >
                                    {option.id}. {option.text}
                                </Button>
                            );
                        })}
                    </View>
                    <View className="mt-4 grid grid-cols-2 gap-2">
                        <Button
                            className="m-0 flex min-h-11 w-full items-center justify-center gap-2 rounded-2xl border border-solid border-line bg-paper px-4 py-2 text-center text-sm leading-normal font-extrabold text-muted [&[disabled]]:text-muted! [&[disabled]]:opacity-55"
                            disabled={index === 0 || undefined}
                            onClick={() => move(index - 1)}
                        >
                            上一题
                        </Button>
                        <Button
                            className="m-0 flex min-h-11 w-full items-center justify-center gap-2 rounded-2xl border border-solid border-line bg-accent-soft px-4 py-2 text-center text-sm leading-normal font-extrabold text-accent-ink [&[disabled]]:text-muted! [&[disabled]]:opacity-55"
                            disabled={index === quiz.questions.length - 1 || undefined}
                            onClick={() => move(index + 1)}
                        >
                            下一题
                        </Button>
                    </View>
                </>
            )}
            {error ? <Text className="mt-3 block rounded-xl bg-danger-soft p-3 text-sm text-danger">{error}</Text> : null}
            <Button
                className="m-0 mt-4 flex min-h-11 w-full items-center justify-center gap-2 rounded-2xl border border-solid border-transparent bg-accent bg-action-gradient px-4 py-2 text-center text-sm leading-normal font-extrabold text-white shadow-action [&[disabled]]:opacity-55"
                disabled={busy || (!frozen && answeredCount !== quiz.questions.length) || undefined}
                onClick={() => void submit()}
            >
                {busy ? '正在交卷' : frozen?.submissionId ? '查看复盘' : frozen ? '重试交卷' : '交卷'}
            </Button>
            {frozen?.submissionId ? (
                <Button
                    className="m-0 mt-3 flex min-h-11 w-full items-center justify-center gap-2 rounded-2xl border border-solid border-line bg-accent-soft px-4 py-2 text-center text-sm leading-normal font-extrabold text-accent-ink [&[disabled]]:text-muted! [&[disabled]]:opacity-55"
                    disabled={busy || undefined}
                    onClick={restart}
                >
                    再答一次
                </Button>
            ) : null}
        </View>
    );
}
