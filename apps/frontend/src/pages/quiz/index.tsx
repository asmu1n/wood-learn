import { Button, Text, View } from '@tarojs/components';
import Taro, { useRouter } from '@tarojs/taro';
import { useCallback } from 'react';

import { PageLayout } from '@/components/page_layout';
import { getQuizTask } from '@/features/quiz/api';
import { QuizAttempt } from '@/features/quiz/quiz_attempt';
import { isResourceId } from '@/features/quiz/uuid';
import { usePolling } from '@/hooks/use_polling';

function TaskStatus({ message, retry }: { message: string; retry?: () => void }) {
    return (
        <View className="mx-auto my-12 grid max-w-120 gap-4 text-center">
            <Text className="mb-4 block text-xl leading-(--leading-subheading) font-black wide:text-2xl" aria-live="polite">
                {message}
            </Text>
            {retry ? (
                <Button className="sleeve-button quiz-button rule-strong bg-sleeve-ink text-sleeve-paper" onClick={retry}>
                    继续查询
                </Button>
            ) : null}
            <Button className="sleeve-button quiz-button rule-strong" onClick={() => Taro.switchTab({ url: '/pages/index/index' })}>
                返回闯关
            </Button>
        </View>
    );
}

function QuizTaskPage({ taskId }: { taskId: string }) {
    const load = useCallback(() => getQuizTask(taskId), [taskId]);
    const { value, error, retry } = usePolling(load);
    const quiz = value?.result;

    if (value?.status === 'completed' && quiz?.questions.length && !error) {
        return <QuizAttempt key={`${value.userId}:${quiz.quizId}`} quiz={quiz} userId={value.userId} />;
    }
    if (error) return <TaskStatus message={error} retry={retry} />;
    if (value?.status === 'failed') return <TaskStatus message={value.error || '题目生成失败'} />;
    if (value?.status === 'completed') return <TaskStatus message="出题结果不可用" />;
    return <TaskStatus message={value?.status === 'pending' ? '正在排队出题' : value?.status === 'running' ? '正在生成题目' : '正在查询题目'} />;
}

export default function QuizPage() {
    const { taskId } = useRouter().params;
    return (
        <PageLayout header="SIDE B / 答题">
            {isResourceId(taskId) ? <QuizTaskPage key={taskId} taskId={taskId} /> : <TaskStatus message="缺少有效的出题任务 ID。" />}
        </PageLayout>
    );
}
