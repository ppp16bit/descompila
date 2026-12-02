export type ProgramInput = {
  id: number;
  value: string;
};

export type ExecutionPayload = {
  source: string;
  inputs: string[];
};

export type ValidationIssue = {
  code: 'too_many_inputs' | 'input_too_large' | 'inputs_too_large' | 'request_too_large';
  message: string;
};

export const MAX_INPUTS = 256;
export const MAX_INPUT_BYTES = 4_096;
export const MAX_TOTAL_INPUT_BYTES = 65_536;
export const MAX_SOURCE_BYTES = 65_536;
export const MAX_REQUEST_BYTES = 131_072;

const encoder = new TextEncoder();

export function utf8Bytes(value: string): number {
  return encoder.encode(value).byteLength;
}

export function inputValues(inputs: readonly ProgramInput[]): string[] {
  return inputs.map((input) => input.value);
}

export function createExecutionPayload(
  source: string,
  inputs: readonly ProgramInput[],
): ExecutionPayload {
  return { source, inputs: inputValues(inputs) };
}

export function moveProgramInput(
  inputs: readonly ProgramInput[],
  id: number,
  direction: -1 | 1,
): ProgramInput[] {
  const index = inputs.findIndex((input) => input.id === id);
  const destination = index + direction;
  if (index < 0 || destination < 0 || destination >= inputs.length) return [...inputs];
  const reordered = [...inputs];
  [reordered[index], reordered[destination]] = [reordered[destination], reordered[index]];
  return reordered;
}

export function validateExecutionPayload(payload: ExecutionPayload): ValidationIssue | null {
  if (payload.inputs.length > MAX_INPUTS) {
    return {
      code: 'too_many_inputs',
      message: `Há mais de ${MAX_INPUTS} entradas. Remova algumas antes de executar.`,
    };
  }

  let total = 0;
  for (let index = 0; index < payload.inputs.length; index += 1) {
    const size = utf8Bytes(payload.inputs[index]);
    if (size > MAX_INPUT_BYTES) {
      return {
        code: 'input_too_large',
        message: `A entrada ${index + 1} excede ${MAX_INPUT_BYTES.toLocaleString('pt-BR')} bytes. Reduza seu conteúdo.`,
      };
    }
    total += size;
  }

  if (total > MAX_TOTAL_INPUT_BYTES) {
    return {
      code: 'inputs_too_large',
      message: `As entradas somam mais de ${MAX_TOTAL_INPUT_BYTES.toLocaleString('pt-BR')} bytes. Reduza o conteúdo total.`,
    };
  }

  const body = JSON.stringify(payload);
  if (utf8Bytes(body) > MAX_REQUEST_BYTES) {
    return {
      code: 'request_too_large',
      message: `O JSON completo excede ${MAX_REQUEST_BYTES.toLocaleString('pt-BR')} bytes, mesmo com as entradas dentro das cotas individuais.`,
    };
  }
  return null;
}

export class RequestSequence {
  private value = 0;

  start(): number {
    this.value += 1;
    return this.value;
  }

  invalidate(): void {
    this.value += 1;
  }

  isCurrent(id: number): boolean {
    return id === this.value;
  }
}
