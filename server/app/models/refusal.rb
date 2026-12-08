# Refusal is an answer to a request the site won't carry out: its status, the
# reason in plain words, and any headers it needs, such as Retry-After.
class Refusal < StandardError
  attr_reader :status, :headers

  def initialize(status, message, headers = {})
    super(message)
    @status = status
    @headers = headers
  end
end
