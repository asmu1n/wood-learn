export type TaskStatus = 'pending' | 'running' | 'completed' | 'failed';
export type Difficulty = 'easy' | 'medium' | 'hard' | 'mixed';

export interface QuizRequest {
    topic: string;
    questionCount: number;
    difficulty: Difficulty;
    documentId?: string;
    generateImages?: boolean;
    webSearch?: boolean;
    sourceUrls?: string[];
}

export interface Question {
    id: string;
    type: 'single' | 'multiple' | 'judge';
    stem: string;
    options: { id: string; text: string }[];
    difficulty: Exclude<Difficulty, 'mixed'>;
    knowledgePoint: string;
    imageUrl?: string;
}

interface Notice {
    code: string;
    message: string;
}

export interface Quiz {
    quizId: string;
    title: string;
    summary: string;
    questions: Question[];
    knowledgeSource?: { documentId: string; fileName: string; chunkCount: number };
    imageNotices?: Notice[];
    sources?: { url: string; title?: string; kind: 'search' | 'extract' }[];
    webNotices?: Notice[];
}

export interface QuizTask {
    taskId: string;
    status: TaskStatus;
    result?: Quiz;
    error?: string;
}

export interface Answer {
    questionId: string;
    selectedOptionIds: string[];
    durationMs: number;
}

export interface FrozenAttempt {
    key: string;
    answers: Answer[];
    submissionId?: string;
}

interface AnswerResult extends Omit<Answer, 'durationMs'> {
    durationMs?: number;
    correctOptionIds: string[];
    correct: boolean;
    explanation: string;
}

export interface Score {
    submissionId: string;
    quizId: string;
    correctCount: number;
    questionCount: number;
    experienceGained: number;
    results: AnswerResult[];
    createdAt: string;
}

export interface Report extends Score {
    status: TaskStatus;
    feedback?: { summary: string; recommendations: string[] };
    error?: string;
}
