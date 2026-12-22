import { describe, expect, it } from 'vitest'
import { probeFinalAnswer, probeAnswerMatch } from '../probeAnswer'

describe('probe final answer extraction', () => {
  it.each([
    ['答案先考虑 29，但有反例；正确方案取9颗圆形与12颗五角星。\n21', '21', 21],
    ['答案先考虑1/4，结合条件修正概率。\n1/5', '1/5', 0.2],
    ['答案在推导中写过21，但最后结论如下。\n29', '29', 29],
    ['推导中考虑过 29，但不成立。\n最终答案: 21', '21', 21],
    ['**最终答案：** $\\boxed{\\frac{1}{5}}$', '1/5', 0.2],
    ['最少取出 21 颗糖果。\n\nFinal answer: 21 candies.', '21 candies.', 21],
    ['最终答案:\n\\boxed{26}', '26', 26],
    ['最终答案：1（即1号嫌疑人）', '1（即1号嫌疑人）', 1],
    ['最终答案：嫌疑人 1 号', '嫌疑人 1 号', 1],
    ['最终答案：20 分钟（总用时）', '20 分钟（总用时）', 20],
    ['最终答案：10只袜子', '10只袜子', 10],
    ['最终答案：$\\boxed{20\\,\\text{minutes}}$', '20minutes', 20],
    ['最终答案: 最小 \\(k_1+k_2=26\\)，可取 \\(k_1=17,\\ k_2=9\\)。', '最小 k_1+k_2=26，可取 k_1=17, k_2=9。', 26],
    ['最终答案: k_{1}+k_{2}=26，k_{1}=17，k_{2}=9。', 'k_{1}+k_{2}=26，k_{1}=17，k_{2}=9。', 26],
    ['最终答案: ２６ 个', '２６ 个', 26],
    ['最终答案：20%', '20%', 0.2],
    ['最终答案：\\(\\mathbf{201}\\)', '201', 201],
    ['最终答案：\n**7**\n以上是完整结论。', '7', 7],
    ['最终答案：21，因为取20颗仍有反例。', '21，因为取20颗仍有反例。', 21],
    ['The answer is 20 minutes.', '20 minutes.', 20],
    ['因此答案是：\n\\[\n\\boxed{29\\text{ 个}}\n\\]', '29 个', 29],
    ['推导取 20 颗仍无法成功，因此最小值确为 **21 颗**。', '21 颗', 21],
  ])('extracts a clear conclusion from %s', (text, answer, value) => {
    expect(probeFinalAnswer(text)).toEqual({ text: answer, value })
  })
  it('compares only the conclusion and handles equivalent fractions', () => {
    expect(probeAnswerMatch('曾考虑 21。\n最终答案: 29', '21')).toBe(false)
    expect(probeAnswerMatch('最终答案: 0.2', '1/5')).toBe(true)
    expect(probeAnswerMatch('最终答案: 21 或 29', '21')).toBeUndefined()
    expect(probeAnswerMatch('最终答案: 21（或者29）', '21')).toBeUndefined()
    expect(probeAnswerMatch('最终答案: 20-21', '21')).toBeUndefined()
    expect(probeAnswerMatch('最终答案: k_1+k_2=25 或 k_1+k_2=26', '26')).toBeUndefined()
    expect(probeAnswerMatch('最终答案: 1/0', '1')).toBeUndefined()
    expect(probeAnswerMatch('无法确定，题中包含 21 这个数', '21')).toBeUndefined()
    expect(probeFinalAnswer('<think>最终答案: 99</think>\n最终答案: 7').value).toBe(7)
  })
})
