/** Compare only an explicit conclusion, never a number found in the derivation. */
export function probeFinalAnswer(text: string): { text: string; value?: number } {
  const clean = text.replace(/<think>[\s\S]*?<\/think>/gi, '')
    .replace(/\\(?:d?frac)\s*\{([^{}]+)\}\s*\{([^{}]+)\}/g, '$1/$2')
    .replace(/\\(?:text|mathrm|mathbf|textbf)\{([^{}]*)\}/g, '$1')
    .replace(/\\ /g, ' ')
    .replace(/\\[,;!]|\\(?:left|right)\b/g, '')
  const lines = clean.split(/\r?\n/).map(line => line.replace(/[*`#$]/g, '').trim()).filter(Boolean)
  const label = /(?:最终答案|最终结果|答案|final\s+answer|the\s+answer\s+is|^answer\b|^结论(?=\s*[:：=是为]))\s*(?:[:：=]|是|为|is)*\s*/i
  const reversedIndex = [...lines].reverse().findIndex(line => label.test(line))
  const index = reversedIndex < 0 ? -1 : lines.length - reversedIndex - 1
  const labeled = index >= 0 ? lines[index]! : ''
  const tail = labeled ? labeled.slice((labeled.match(label)?.index || 0) + labeled.match(label)![0].length).replace(/^[:：=\s]+/, '') : ''
  const boxed = [...clean.matchAll(/\\boxed\{([^{}]+)\}/g)].at(-1)?.[1]
  const concluding = lines.at(-1)?.match(/(?:最小值|最少(?:需要)?(?:取出|拿出)?|答案|结果)\s*(?:确为|为|是|需要)?\s*(\d+(?:\.\d+)?(?:\s*\/\s*\d+)?\s*(?:颗(?:糖果)?|个(?:糖果)?|次|步|分钟)?)[。.!！]?$/)?.[1]
  const nextLine = index >= 0 && !tail ? lines.slice(index + 1).find(line => !/^\\[()[\]]$/.test(line)) : ''
  const finalLine = lines.at(-1) || ''
  const bareFinal = /^-?\d+(?:\.\d+)?(?:\s*\/\s*-?\d+(?:\.\d+)?)?$/.test(finalLine.normalize('NFKC')) ? finalLine : ''
  const answer = (bareFinal || tail || nextLine || boxed || concluding || finalLine)
    .replace(/\\boxed\{([^{}]+)\}/g, '$1').replace(/\\[()[\]]/g, '').trim()
  // A conclusion may give the required total followed by a valid allocation.
  // Only inspect that conclusion, and reject conflicting totals explicitly.
  const totalSource = answer.normalize('NFKC').replace(/_\{([12])\}/g, '_$1')
  const totals = [...totalSource.matchAll(/k_?1\s*\+\s*k_?2\s*=\s*(\d+(?:\.\d+)?)(?![\d.])/gi)]
  const totalValues = [...new Set(totals.map(match => Number(match[1])))]
  if (totalValues.length === 1 && /^(?:(?:最小(?:值|总数)?(?:为|是)?|最少|总(?:和|数|计)(?:为|是)?|minimum)\s*)?k_?1\s*\+\s*k_?2\s*=/i.test(totalSource.trim()) && !/(?:不等于|不是|或|\bor\b)/i.test(totalSource.slice(0, totals[0]!.index!))) {
    return { text: answer.slice(0, 300), value: totalValues[0] }
  }
  if (totalValues.length > 1) return { text: answer.slice(0, 300) }
  let numeric = answer.normalize('NFKC').replace(/^(?:最少(?:需要|取出|拿出)?|需要|应(?:该)?(?:取出|选择|吃)?|共(?:需|计)?|therefore[,，]?|at\s+least)\s*/i, '')
    .replace(/^(?:(?:小偷|嫌疑人|盗贼)(?:是|为)?\s*|suspect\s*(?:number|no\.)?\s*)/i, '')
    .trim()
  // Explanation after a clear answer is not another proposed answer. Reject
  // alternatives before stripping annotations, including nested alternatives.
  if (/(?:或者|或|还是|不确定|至|到|\bor\b|\bto\b)|\d\s*[-–~～、]\s*\d/i.test(numeric)) return { text: answer.slice(0, 300) }
  numeric = numeric.replace(/\s*[（(][^()（）]*[)）]\s*[。.!！]?$/, '')
    .replace(/\s*[,，;；。]\s*(?:因为|即|也就是|对应|因此|since|because)[\s\S]*$/i, '')
    .replace(/\s*(?:颗(?:糖果)?|个(?:糖果)?|只(?:袜子)?|双(?:袜子)?|对|号(?:嫌疑人)?|次|步|分钟|min(?:utes)?|cand(?:y|ies)|socks?|pairs?)[。.!！]?$/i, '')
    .replace(/[。.!！]$/, '').replace(/\s/g, '')
  const match = numeric.match(/^(-?\d+(?:\.\d+)?)(?:\/(-?\d+(?:\.\d+)?))?(%)?$/)
  const value = match ? Number(match[1]) / Number(match[2] || 1) / (match[3] ? 100 : 1) : undefined
  return { text: answer.slice(0, 300), ...(value !== undefined && Number.isFinite(value) ? { value } : {}) }
}

export function probeAnswerMatch(text: string, standard: string): boolean | undefined {
  const actual = probeFinalAnswer(text).value
  const expected = probeFinalAnswer(standard).value
  return actual === undefined || expected === undefined ? undefined : Math.abs(actual - expected) < 1e-9
}
