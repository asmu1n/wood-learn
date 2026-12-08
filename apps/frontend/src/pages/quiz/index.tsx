import { Button, Text, View } from '@tarojs/components';
import Taro, { useRouter } from '@tarojs/taro';
import { useCallback } from 'react';

import { PageLayout } from '@/components/page-layout';
import { getQuizTask } from '@/features/quiz/api';
import { QuizAttempt } from '@/features/quiz/quiz-attempt';
import { QuizSources } from '@/features/quiz/quiz-sources';
import { isResourceId } from '@/features/quiz/uuid';
import { usePolling } from '@/hooks/use-polling';

function QuizTaskPage({ taskId }: { taskId: string }) {
    const load = useCallback(() => getQuizTask(taskId), [taskId]);
    const { value, error, retry } = usePolling(load);
    const quiz = value?.result;

    if (value?.status === 'completed' && quiz?.questions.length && !error) {
        return (
            <PageLayout tone="quiz">
                <View className="mb-4 rounded-2xl border border-solid border-line bg-paper px-4 py-3">
                    <Text className="block text-base font-extrabold text-warm-ink">{quiz.title}</Text>
                    {quiz.summary ? <Text className="mt-1 block text-sm text-muted">{quiz.summary}</Text> : null}
                </View>
                <QuizAttempt key={`${value.userId}:${quiz.quizId}`} quiz={quiz} userId={value.userId} />
                <View className="m-0 mt-3 flex min-h-11 w-full items-center justify-center gap-2 rounded-2xl border border-solid border-line bg-accent-soft px-4 py-2 text-center text-sm leading-normal font-extrabold text-accent-ink">
                    <QuizSources quiz={quiz} />
                </View>
            </PageLayout>
        );
    }

    const status =
        error ||
        (value?.status === 'failed'
            ? value.error || '题目生成失败'
            : value?.status === 'completed'
              ? '出题结果不可用'
              : value?.status === 'pending'
                ? '正在排队出题'
                : value?.status === 'running'
                  ? '正在生成题目'
                  : '正在查询题目');

    return (
        <PageLayout title="答题" tone="quiz">
            <View className="rounded-2xl border border-solid border-line bg-white px-4 py-4 text-center shadow-paper">
                <Text className="block">{status}</Text>
                {error ? (
                    <Button
                        className="m-0 mt-4 flex min-h-11 w-full items-center justify-center gap-2 rounded-2xl border border-solid border-transparent bg-accent bg-action-gradient px-4 py-2 text-center text-sm leading-normal font-extrabold text-white shadow-action"
                        onClick={retry}
                    >
                        继续查询
                    </Button>
                ) : null}
                <Button
                    className="m-0 mt-3 flex min-h-11 w-full items-center justify-center gap-2 rounded-2xl border border-solid border-line bg-accent-soft px-4 py-2 text-center text-sm leading-normal font-extrabold text-accent-ink"
                    onClick={() => Taro.switchTab({ url: '/pages/index/index' })}
                >
                    返回闯关
                </Button>
            </View>
        </PageLayout>
    );
}

export default function QuizPage() {
    const { taskId } = useRouter().params;
    return isResourceId(taskId) ? (
        <QuizTaskPage key={taskId} taskId={taskId} />
    ) : (
        <PageLayout title="答题" tone="quiz">
            <Text>缺少有效的出题任务 ID。</Text>
            <Button
                className="m-0 mt-3 flex min-h-11 w-full items-center justify-center gap-2 rounded-2xl border border-solid border-line bg-accent-soft px-4 py-2 text-center text-sm leading-normal font-extrabold text-accent-ink"
                onClick={() => Taro.switchTab({ url: '/pages/index/index' })}
            >
                返回闯关
            </Button>
        </PageLayout>
    );
}
